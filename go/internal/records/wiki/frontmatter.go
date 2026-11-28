package wiki

import (
	"errors"
	"math"
	"math/big"
	"strings"
	"time"

	"ccnavi/internal/infra/isotime"
	"ccnavi/internal/infra/ospath"
	"ccnavi/internal/infra/textutil"
	"ccnavi/internal/infra/yaml"
)

// headLimit は frontmatter を探す頭の長さ（字数）。
const headLimit = 64 * 1024

// frontMatter は頭の frontmatter（--- で囲んだ YAML）のマップ。読めなければ理由。
func frontMatter(text string) (*yaml.Map, string) {
	// 頭の BOM は並んでいても全部外す（SkipBOM は 1 つだけ外す）。frontmatter が見つからない原因にしないため。
	body, state := yaml.FrontBody(strings.TrimLeft(textutil.Head(text, headLimit), yaml.BOM), yaml.FrontStyle{DocEnd: true})
	switch state {
	case yaml.FrontAbsent:
		return nil, "frontmatter が無い"
	case yaml.FrontUnclosed:
		return nil, "frontmatter が閉じていない"
	}
	data, err := yaml.Load(body)
	if err != nil {
		var yerr *yaml.Error
		if !errors.As(err, &yerr) {
			return nil, "frontmatter を YAML として読めない"
		}
		return nil, "frontmatter を YAML として読めない (" + string(yerr.Class()) + ")"
	}
	m, ok := data.(*yaml.Map)
	if !ok {
		return nil, "frontmatter が対応表（key: value）でない"
	}
	return m, ""
}

// text は文字列の欄。無い・null は空。
func text(data *yaml.Map, name string, required bool) (string, string) {
	value := data.Get(name)
	if value == nil {
		if required {
			return "", name + " が無い"
		}
		return "", ""
	}
	s, ok := value.(string)
	if !ok {
		return "", name + " が文字列でない"
	}
	if required && ospath.Strip(s) == "" {
		return "", name + " が空"
	}
	return ospath.Strip(s), ""
}

// strs は文字列の一覧の欄。無い・null は空の一覧。
func strs(data *yaml.Map, name string) ([]string, string) {
	value := data.Get(name)
	if value == nil {
		return nil, ""
	}
	list, ok := yaml.Strings(value)
	if ok {
		for _, v := range list {
			if ospath.Strip(v) == "" {
				ok = false
			}
		}
	}
	if !ok {
		return nil, name + " が空でない文字列の一覧でない"
	}
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = ospath.Strip(v)
	}
	return out, ""
}

// unique は同じ綴りの重複を除く。大文字小文字は区別せず、最初に出た綴りを残す。
func unique(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		if !seen[key(v)] {
			seen[key(v)] = true
			out = append(out, v)
		}
	}
	return out
}

func target(data *yaml.Map) (Target, bool) {
	s, ok := data.Get("target").(string)
	if !ok {
		return "", false
	}
	for _, t := range targets {
		if string(t) == s {
			return t, true
		}
	}
	return "", false
}

func targetProblem() string { return "target が " + targetsText() + " のどれでもない" }

// ParsePattern はパターンの frontmatter を読む。壊れていれば理由（空でない文字列）。
func ParsePattern(name, body string) (Pattern, string) {
	data, problem := frontMatter(body)
	if problem != "" {
		return Pattern{}, problem
	}
	if s, ok := data.Get("type").(string); !ok || s != DocType {
		return Pattern{}, "type が " + DocType + " でない"
	}
	t, ok := target(data)
	if !ok {
		return Pattern{}, targetProblem()
	}
	sources, problem := strs(data, "sources")
	if problem != "" {
		return Pattern{}, problem
	}
	if len(sources) == 0 {
		return Pattern{}, "sources が空（観測元が無い）"
	}
	title, problem := text(data, "title", false)
	if problem == "" {
		_, problem = text(data, "description", false)
	}
	for _, other := range []string{"tags", "keywords"} {
		if problem == "" {
			_, problem = strs(data, other)
		}
	}
	if problem != "" {
		return Pattern{}, problem
	}
	return Pattern{name: name, target: t, Sources: unique(sources), title: title}, ""
}

// counts は patterns（パターン名から観測元の数）。同じ名前（前後の空白を除いて）は後の数で置き換える。
func counts(value any) ([]PatternCount, string) {
	if value == nil {
		return nil, ""
	}
	m, ok := value.(*yaml.Map)
	if !ok {
		return nil, "patterns がパターン名から観測元の数への対応表でない"
	}
	var out []PatternCount
	index := map[string]int{}
	for k, v := range m.All() {
		name, ok := k.(string)
		if !ok || ospath.Strip(name) == "" {
			return nil, "patterns のパターン名が文字列でない"
		}
		n, ok := count(v)
		if !ok {
			return nil, "patterns の " + name + " の数が 0 以上の整数でない"
		}
		name = ospath.Strip(name)
		if i, seen := index[name]; seen {
			out[i].Count = n
			continue
		}
		index[name] = len(out)
		out = append(out, PatternCount{name, n})
	}
	return out, ""
}

// count は 0 以上の整数（真偽を除く）。int に収まらない数は上限にする。
func count(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, x >= 0
	case *big.Int:
		return math.MaxInt, x.Sign() >= 0
	}
	return 0, false
}

func decision(data *yaml.Map) (Decision, bool) {
	s, ok := data.Get("status").(string)
	if !ok {
		return "", false
	}
	for _, d := range decisions {
		if string(d) == s {
			return d, true
		}
	}
	return "", false
}

// parseImpact は採否の記録の frontmatter を読む。壊れていれば理由。
func parseImpact(body string) (Impact, string) {
	data, problem := frontMatter(body)
	if problem != "" {
		return Impact{}, problem
	}
	proposal, problem := text(data, "proposal", true)
	if problem != "" {
		return Impact{}, problem
	}
	t, ok := target(data)
	if !ok {
		return Impact{}, targetProblem()
	}
	files, problem := strs(data, "files")
	if problem != "" {
		return Impact{}, problem
	}
	patterns, problem := counts(data.Get("patterns"))
	if problem != "" {
		return Impact{}, problem
	}
	state, ok := decision(data)
	if !ok {
		return Impact{}, "status が " + decisionsText() + " のどれでもない"
	}
	reason, problem := text(data, "reason", false)
	if problem != "" {
		return Impact{}, problem
	}
	var decided *time.Time
	if raw := data.Get("decided_at"); raw != nil && raw != "" {
		when, problem := moment(raw)
		if problem != "" {
			return Impact{}, problem
		}
		decided = &when
	} else if state != pending {
		return Impact{}, "decided_at が無い（承認待ちのほかは日時が要る）"
	}
	return Impact{proposal, t, files, patterns, state, reason, decided}, ""
}

// moment は decided_at。タイムゾーン付きの日時か、読めない理由。
// 最も新しい記録で状態を決める（wiki.go）ため、タイムゾーンが無いと機械ごとに新旧が変わりうるので受けない。
func moment(value any) (time.Time, string) {
	switch v := value.(type) {
	case yaml.DateTime:
		if !v.HasZone {
			return time.Time{}, noZone
		}
		return v.Time(), ""
	case string:
		when, zoned, ok := isotime.Parse(ospath.Strip(v))
		if !ok {
			return time.Time{}, "decided_at が日時として読めない"
		}
		if !zoned {
			return time.Time{}, noZone
		}
		return when, ""
	}
	return time.Time{}, "decided_at が日時でない"
}

const noZone = "decided_at にタイムゾーンが無い"
