package rules

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"

	"ccnavi/internal/infra/pathmatch"
)

// maxRootLen は、この長さ以上のルートでは {!root} を展開しない。{!root} の展開は入れ子が深く、
// ルートが長いと式の組み立てが RE2 の入れ子の上限（syntax.ErrNestingDepth）に届く。届く長さの半分以下で止める。
// Windows の MAX_PATH は 260 なので、256 字のルートはその時点で実用にならない。
const maxRootLen = 256

// matchEverything は、組み立てられなかった deny・ask に持たせる、何にでも当たる式。
const matchEverything = "^"

// ruleRegexGuide は、regex を RE2（Go の regexp）で読めなかった苦情に添える、書き方の案内。
const ruleRegexGuide = "。regex は RE2 の書き方で、先読み・後読み・後方参照・アトミックグループ・所有的な繰り返しは使えない。" +
	"`\\Z` は `\\z` と書く。`$` は文字列の終わりだけに当たり、`\\s`・`\\w`・`\\d`・`\\b` は ASCII だけを読む"

// unsupported は、ルールの regex に書けない形。RE2 が読めない形のうち、利用者が書きやすいものは、読めない理由を名指しで断る。
// 書ける範囲を狭く保ち、組み合わせ爆発を起こしやすい書き方も断つ。
var unsupported = []struct{ literal, label string }{
	{"(?=", "先読み"},
	{"(?!", "否定先読み"},
	{"(?<=", "後読み"},
	{"(?<!", "否定後読み"},
	{"(?P=", "後方参照"},
	{"(?>", "アトミックグループ"},
}

// unsupportedIn は、使えない書き方を見つけて、その名前を返す。見つからなければ空。名前で指す後方参照（`(?P=name)`）のほか、
// `\` に 1〜9 が続く番号の後方参照（`\1`）も数える。逃がした字（`\\1` の `1`、`\(?=` の `(`）と文字クラスの中
// （`[\1]` は 8 進の字、`[(?=]` はただの字）は書き方として数えない。
func unsupportedIn(expression string) string {
	inClass := false
	for i := 0; i < len(expression); i++ {
		c := expression[i]
		switch {
		case c == '\\':
			if !inClass && i+1 < len(expression) && expression[i+1] >= '1' && expression[i+1] <= '9' {
				return "後方参照"
			}
			if i+1 < len(expression) && expression[i+1] == 'Z' {
				return "`\\Z`（文字列の終わりは `\\z`）"
			}
			i++ // 逃がした字は読み飛ばす
		case inClass:
			inClass = c != ']'
		case c == '[':
			inClass = true
			// 文字クラスの頭の `]`（`^` のあとも）は閉じ括弧でなく字。
			if i+1 < len(expression) && expression[i+1] == '^' {
				i++
			}
			if i+1 < len(expression) && expression[i+1] == ']' {
				i++
			}
		case c == '(':
			for _, u := range unsupported {
				if strings.HasPrefix(expression[i:], u.literal) {
					return u.label
				}
			}
		}
	}
	return ""
}

// generatedQuantifier は、展開した式に繰り返し（`*`・`+`・`{数字`）があるかを返す。逃がした字（`\*`）は数えない。
func generatedQuantifier(expression string) bool {
	runes := []rune(expression)
	for i, r := range runes {
		escaped := i > 0 && runes[i-1] == '\\'
		if escaped {
			continue
		}
		if r == '*' || r == '+' {
			return true
		}
		if r == '{' && i+1 < len(runes) && unicode.IsDigit(runes[i+1]) {
			return true
		}
	}
	return false
}

// skipsAnywhere は、{!root} の直後に続けてよい書き始め（任意の位置まで進む書き方）。
var skipsAnywhere = []string{".*", ".+", `[\s\S]*`, `[\s\S]+`}

// exprOutcome は式 1 つを組み立てた結果の種類。
type exprOutcome int

const (
	// exprBuilt は組み立てられた。式は compiled.re。
	exprBuilt exprOutcome = iota
	// exprFailed は書き方の誤り。苦情は compiled.err で、ルールごと使わない。
	exprFailed
	// exprRefused は書き方は正しいが、この機械では式にできない（{!root} を展開できない・入れ子が深すぎる）。
	// 理由は compiled.refused で、使う側が止める側へ倒すか外すかを決める。
	exprRefused
)

// compiled は式 1 つを組み立てた結果。note は結果の種類に依らない注意（{!root} の後ろの書き方など）。
type compiled struct {
	outcome exprOutcome
	re      *regexp.Regexp
	err     *Problem
	refused string
	note    *Problem
}

// compileExpr は、glob か regex の 1 つを判定に使う式にする。本体・except・when の個別条件は、すべてこの 1 本を通る。
// {root} の置き換え、{!root} の展開、先読み・後方参照の禁止、大文字小文字の無視が食い違わないようにするため。
// label は苦情の頭に付ける語。本体なら空、except なら `except[0] の ` のようになる。
func compileExpr(glob, regex, root, name, label string) compiled {
	fail := func(detail string) compiled {
		return compiled{outcome: exprFailed, err: &Problem{Severity: Error, Rule: name, Detail: label + detail}}
	}
	// 1. {root}・{!root} の使い方を検査する（置き場所、ワークスペースルートの有無）。
	usesRoot := strings.Contains(regex, RootPlaceholder) || strings.Contains(glob, RootPlaceholder)
	if usesRoot && root == "" {
		return fail("`" + RootPlaceholder + "` を使うにはワークスペースルートが必要です")
	}
	if strings.Contains(glob, notRootPlaceholder) {
		return fail("`" + notRootPlaceholder + "` は `glob` には書けない。`regex: '^" + notRootPlaceholder + "'` と書いてください")
	}
	var note *Problem
	usesNotRoot := strings.Contains(regex, notRootPlaceholder)
	if usesNotRoot {
		if misplaced := notRootPlacement(regex); misplaced != "" {
			return fail(misplaced)
		}
		if root == "" {
			return fail("`" + notRootPlaceholder + "` を使うにはワークスペースルートが必要です")
		}
		if suffix := notRootSuffix(regex); suffix != "" {
			note = &Problem{Severity: Warn, Rule: name, Detail: label + suffix}
		}
	}
	// 2. 式の文字列を作る。regex は {root}・{!root} を展開し、glob は正規表現に直す。
	var expression string
	if regex != "" {
		if u := unsupportedIn(regex); u != "" {
			return fail(u + "は利用できない")
		}
		expression = regex
		if usesRoot {
			expression = strings.ReplaceAll(regex, RootPlaceholder, RootPattern(root))
		}
		if usesNotRoot {
			expanded, refused := expandNotRoot(expression, root)
			if refused != "" {
				return compiled{outcome: exprRefused, refused: refused, note: note}
			}
			expression = expanded
		}
	} else {
		// glob は文字列全体に当たる約束なので先頭に固定する。固定しないと照合を始める位置ごとに末尾まで読み、
		// `*git push*` のような式が長さの 2 乗で遅くなる。
		written := glob
		if usesRoot {
			written = strings.ReplaceAll(glob, RootPlaceholder, RootGlob(root))
		}
		expression = "^" + pathmatch.TranslateGlob(written)
	}
	// 3. 大文字小文字を区別しない式として組み立てる。{!root} を使う式の深すぎる入れ子は、書き方の誤りでなく
	// この機械で組めないもの（exprRefused）として、止める側に倒せるようにする。
	re, err := CompileIgnoreCase(expression)
	switch {
	case err == nil:
		return compiled{outcome: exprBuilt, re: re, note: note}
	case tooDeep(err):
		if usesNotRoot {
			return compiled{outcome: exprRefused, refused: "入れ子が深すぎて組み立てられない", note: note}
		}
		return fail("入れ子が深すぎて組み立てられない")
	}
	return fail("正規表現（RE2）として組み立てられない: " + err.Error() + ruleRegexGuide)
}

// ignoreCase は、式を大文字小文字を区別せずに当てる旗。ルールの式はすべてこれを付けて組む。
const ignoreCase = "(?i)"

// CompileIgnoreCase は式を大文字小文字を区別せずに組む。組めなかったときの文は、旗を付ける前の式について言う
// （利用者が書いた式の苦情に、こちらで足した `(?i)` を出さない）。
func CompileIgnoreCase(expression string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(ignoreCase + expression)
	if err != nil {
		if _, plain := regexp.Compile(expression); plain != nil {
			err = plain
		}
	}
	return re, err
}

// PatternText は組んだ式の、旗（ignoreCase）を除いた書いたとおりの形。比べるキーと診断が使う。
func PatternText(re *regexp.Regexp) string { return strings.TrimPrefix(re.String(), ignoreCase) }

// tooDeep は RE2 が入れ子の深さか大きさの上限で式を断ったか。
func tooDeep(err error) bool {
	var se *syntax.Error
	return errors.As(err, &se) && (se.Code == syntax.ErrNestingDepth || se.Code == syntax.ErrLarge)
}

// CompileCondition は、ルールの外で glob か regex の 1 つを、ルールと同じ読み方で組み立てる。ターン分離のゲートなど、
// ルールファイルに書かない組み込みの宣言のために使う。{root} と {!root} は使えない。組み立てられなければ式は nil で、理由を返す。
func CompileCondition(glob, regex, name string) (*regexp.Regexp, string) {
	built := compileExpr(glob, regex, "", name, "")
	switch built.outcome {
	case exprFailed:
		return nil, built.err.Detail
	case exprRefused:
		return nil, built.refused
	}
	return built.re, ""
}

// notRootPlacement は、{!root} の置き場所への苦情。置けるのは `^` の直後に 1 回だけで、直後に量化子は書けない。
// 展開結果ごと省けると「外だけを止める」式がどの対象にも当たってしまうため。
func notRootPlacement(expression string) string {
	if strings.Count(expression, notRootPlaceholder) > 1 {
		return "`" + notRootPlaceholder + "` は 1 つの式に 1 回だけ書ける"
	}
	head := "^" + notRootPlaceholder
	if !strings.HasPrefix(expression, head) {
		return "`" + notRootPlaceholder + "` は `^` の直後にしか書けない。" +
			"展開されるのは「先頭から、外だと確定するところまで」を読み進める式で、" +
			"前に何かを置くと意味を持たない"
	}
	rest := expression[len(head):]
	if rest != "" && strings.ContainsRune("?*+{", rune(rest[0])) {
		return "`" + notRootPlaceholder + "` の直後に量化子（`" + rest[:1] + "`）は書けない。" +
			"展開結果ごと省略したり繰り返したりできてしまい、" +
			"「外だけを止める」はずの式がどの対象にもヒットするようになる"
	}
	return ""
}

// notRootSuffix は、{!root} の後ろに続く式への苦情（warn）。展開した式が読み終わる位置は、パスの区切りとは限らない。
// そのため、区切りを前提にした書き方は意図どおりに動かない。
func notRootSuffix(expression string) string {
	rest := expression[len("^"+notRootPlaceholder):]
	if rest == "" {
		return ""
	}
	for _, s := range skipsAnywhere {
		if strings.HasPrefix(rest, s) {
			return ""
		}
	}
	shown := []rune(rest)
	if len(shown) > 16 {
		shown = shown[:16]
	}
	return "`" + notRootPlaceholder + "` の直後に `" + string(shown) + "` が続いている。" +
		"展開した式がマッチし終える位置はパスの区切りとは限らないので、区切りを前提にした" +
		"表記は意図どおりに動かない。任意の位置から続けるなら `.*` で受けてください"
}

// expandNotRoot は {!root} を展開した式を返す。組み立てられなければ (元の式, 理由) を返す。
func expandNotRoot(expression, root string) (string, string) {
	real := realRoot(root)
	if real == "" {
		return expression, "ワークスペースルートが区切りだけで、「外」を決められない"
	}
	if n := len([]rune(real)); n >= maxRootLen {
		return expression, fmt.Sprintf("ワークスペースルートが長すぎて `%s` を組み立てられない（%d 字 / 上限 %d 字）",
			notRootPlaceholder, n, maxRootLen-1)
	}
	generated := notRootPattern(real)
	// 生成した部分が約束（繰り返しも先読みも含まない）を守っているかを見る。いまの組み立てでは発火しない備え。
	if generatedQuantifier(generated) || unsupportedIn(generated) != "" {
		return expression, "展開した式が契約を守っていない（組み立ての不具合）"
	}
	return strings.ReplaceAll(expression, notRootPlaceholder, generated), ""
}

// degrade は {!root} を組み立てられなかったときの扱いを決める。deny・ask は match のすべてに当てて止める。
// allow はルールごと使わない。当たったものとして扱うと、ccnavi が判定を返さない範囲が広がるため。
// 書いた文面は残し、止めた説明は DegradedMessage に持つ。
func degrade(rule *Rule, section Decision, name, detail string) (*Rule, Problem) {
	problem := Problem{Severity: Error, Rule: name, Detail: detail}
	if section == Allow {
		return nil, problem
	}
	rule.Compiled = regexp.MustCompile(matchEverything)
	rule.DegradedMessage = detail + "。保護が消えるのを避けるため、ルール '" + degradedRuleName + "' が見るツール" +
		"（" + rule.Match + "）を止めています。ワークスペースをもっと浅い場所へ移すか、" +
		"ユーザに、このルールが書かれているルールファイルから削除してもらってください。"
	return rule, problem
}
