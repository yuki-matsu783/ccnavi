// Package lookaround は、RE2（Go の regexp）に無い先読み・後読みを、当たりの前後の字の判定として足す。
// 式は前後の条件を含まない形で書き、当たった位置の直前の字と、後ろの文字列を Go の関数で見る。条件を満たさない当たりは、
// 1 字ずらして探し直す。後戻りする照合と違い、同じ始まりで別の長さは試さない。
// 式は先頭を固定する書き方（`^`・`\A`）を含まない（探し直すときに文字列を切り出すため）。探し直すときは切り出した文字列で探すので、`\b` は切り出しの先頭を境界と見る。
package lookaround

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Pattern は式と、当たりの前後の字の条件。条件が nil なら見ない。
type Pattern struct {
	Re *regexp.Regexp
	// Before は当たりの直前の字（無ければ ok が偽）を受けて、当たりを認めるか。
	Before func(prev rune, ok bool) bool
	// After は当たりの後ろの文字列を受けて、当たりを認めるか。
	After func(rest string) bool
}

// Find は条件を満たす当たりを、左から重ならずに返す（FindStringSubmatchIndex と同じ並びの位置。バイトの位置）。
func (p Pattern) Find(text string) [][]int {
	if p.Before == nil && p.After == nil {
		return p.Re.FindAllStringSubmatchIndex(text, -1)
	}
	var out [][]int
	for pos := 0; pos <= len(text); {
		loc := p.Re.FindStringSubmatchIndex(text[pos:])
		if loc == nil {
			break
		}
		for i := range loc {
			if loc[i] >= 0 {
				loc[i] += pos
			}
		}
		if p.accepts(text, loc) {
			out = append(out, loc)
			pos = max(loc[1], loc[0]+1)
			continue
		}
		_, step := utf8.DecodeRuneInString(text[loc[0]:])
		pos = loc[0] + max(step, 1)
	}
	return out
}

// Anchored は text の先頭から始まる当たり。式は `^` で始める。条件を満たさなければ nil。
func (p Pattern) Anchored(text string) []int {
	loc := p.Re.FindStringSubmatchIndex(text)
	if loc == nil || (p.After != nil && !p.After(text[loc[1]:])) {
		return nil
	}
	return loc
}

func (p Pattern) accepts(text string, loc []int) bool {
	if p.Before != nil {
		prev, n := utf8.DecodeLastRuneInString(text[:loc[0]])
		if !p.Before(prev, n > 0) {
			return false
		}
	}
	return p.After == nil || p.After(text[loc[1]:])
}

// Plain は前後の条件が無い式。
func Plain(expr string) Pattern { return Pattern{Re: regexp.MustCompile(expr)} }

// Replace は条件を満たす当たりを、repl の答え（当たりの位置を受ける）に置き換える。
func (p Pattern) Replace(text string, repl func(loc []int) string) string {
	var out strings.Builder
	last := 0
	for _, loc := range p.Find(text) {
		out.WriteString(text[last:loc[0]])
		out.WriteString(repl(loc))
		last = loc[1]
	}
	out.WriteString(text[last:])
	return out.String()
}

// Group は当たり loc の名前つきグループの文字列（無ければ空）。
func (p Pattern) Group(text string, loc []int, name string) string {
	i := p.Re.SubexpIndex(name)
	if i < 0 || loc[2*i] < 0 {
		return ""
	}
	return text[loc[2*i]:loc[2*i+1]]
}
