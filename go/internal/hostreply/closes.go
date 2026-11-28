package hostreply

import (
	"regexp"
	"strconv"
	"unicode"
	"unicode/utf8"

	"ccnavi/internal/infra/lookaround"
	"ccnavi/internal/infra/pathcase"
)

// MR の本文の閉じる語の読み方。ホストが本文から issue を閉じる書き方に合わせ、ホストの種類（github・gitlab）で分ける。
//
//   - GitHub: 語は close・closes・closed・fix・fixes・fixed・resolve・resolves・resolved。続けて `:` を置いてもよく、
//     空白のあとに 1 つの指定
//   - GitLab: 既定の閉じる語の形（default closing pattern）。語は GitHub の語に closing・fixing・resolving と
//     implement・implements・implemented・implementing を足したもの。`:` と空白のあとに `issue`・`issues` を挟んでよく、
//     指定を `,`・`and`・空白で区切って並べられる（`Closes #1, #2 and #3`）
//
// 指定は `#<番号>`・`<owner>/<repo>#<番号>`・issue の URL。語の大文字小文字は問わず、語の一部（`precloses`・`bug-fix`）は
// 拾わない。否定（`does not close #1`）はホストと同じく見分けない。コードブロック・インラインのコード・HTML の注釈・
// 引用の行の中の文字は除いてから読む。sh の start（GitHub で GraphQL を断られたときの代わり）と Chrome 拡張の
// 「始める」（WASM の closes。GitHub と GitLab）が同じこの読み方を使う。
var (
	bodyFence   = regexp.MustCompile("(?s)```.*?```")
	bodyComment = regexp.MustCompile("(?s)<!--.*?-->")
	bodyCode    = regexp.MustCompile("`[^`\n]*`")
	bodyQuote   = regexp.MustCompile(`(?m)^[ \t]*>[^\n]*`)

	// 指定 1 つ（文字列の先頭から）。入れ子のグループ（GitLab の group/sub/proj）も 1 つのリポジトリの指定として読む。
	// 指定の直後に英数字・`_` が続けば別の語（refEnds）。
	closingRef = lookaround.Pattern{
		Re: regexp.MustCompile(`(?i)^(?:https?://[^\s/]+/(?P<urlrepo>[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+?)/(?:-/)?issues/(?P<urlnum>[0-9]+)` +
			`|(?P<repo>[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+)?#(?P<num>[0-9]+))`),
		After: refEnds,
	}
	// 語と指定の並び（1 つの節）。節の始まりは、語（`:` と空白が続く）で、語の直前が英数字・`_`・`-` でないこと。
	// 並べた指定（GitLab）は、区切り（`,`・`and`・空白）と `issue` を挟んで読む（nextRef）。
	closingClause = map[string]clauseKind{
		"github": newClause(`close[sd]?|fix(?:e[sd])?|resolve[sd]?`, false),
		"gitlab": newClause(`clos(?:e[sd]?|ing)|fix(?:e[sd]|ing)?|resolv(?:e[sd]?|ing)|implement(?:s|ed|ing)?`, true),
	}
	// 最初の指定の前（GitLab は `issue` を挟んでよい）と、続く指定の前（区切りと `issue`）。
	leadIssue = regexp.MustCompile(`(?i)^issues?[ \t]+`)
	nextRef   = regexp.MustCompile(`(?i)^(?:[ \t]*,?[ \t]+and[ \t]+|[ \t]*,?[ \t]*)(?:issues?[ \t]+)?`)
)

// refEnds は指定の直後が英数字・`_` でないか。
func refEnds(rest string) bool {
	r, n := utf8.DecodeRuneInString(rest)
	return n == 0 || !(r < utf8.RuneSelf && (r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)))
}

// clauseKind はホストの種類ごとの節の読み方。
type clauseKind struct {
	start *regexp.Regexp
	many  bool
}

func newClause(words string, many bool) clauseKind {
	return clauseKind{regexp.MustCompile(`(?i)(?:` + words + `):?[ \t]+`), many}
}

// before は節の語の直前が、英数字・`_`・`-` でないか（語の一部の `precloses`・`bug-fix` を拾わない）。
func before(prev rune, ok bool) bool {
	return !ok || !(prev < utf8.RuneSelf && (prev == '_' || prev == '-' || unicode.IsLetter(prev) || unicode.IsDigit(prev)))
}

// refsAt は節の語のあと（text の at）から続く指定を、最初の 1 つから順に読む。GitHub は 1 つだけ。最初の指定が読めなければ
// nil（節として読まない）。各指定は、直後が英数字・`_` でないものだけ。返すのは指定の位置（[始め, 終わり)）と、その当たり。
func (k clauseKind) refsAt(text string, at int) [][]int {
	pos := at
	if k.many {
		if loc := leadIssue.FindStringIndex(text[pos:]); loc != nil && closingRef.Anchored(text[pos+loc[1]:]) != nil {
			pos += loc[1]
		}
	}
	var refs [][]int
	for {
		next := pos
		if len(refs) > 0 {
			sep := nextRef.FindStringIndex(text[pos:])
			if sep == nil {
				break
			}
			next = pos + sep[1]
		}
		loc := closingRef.Anchored(text[next:])
		if loc == nil {
			break
		}
		abs := make([]int, len(loc))
		for i, v := range loc {
			abs[i] = v
			if v >= 0 {
				abs[i] = v + next
			}
		}
		refs = append(refs, abs)
		pos = abs[1]
		if !k.many {
			break
		}
	}
	return refs
}

// ClosesHost は、閉じる語の読み方があるホストの種類か（github・gitlab）。
func ClosesHost(kind string) bool { _, ok := closingClause[kind]; return ok }

// ClosingRefs は、ホストの種類 kind（github・gitlab。ClosesHost で確かめる）の書き方で本文が閉じる issue を
// `<owner/repo>#<番号>` で返す（出てきた順）。番号だけの指定には repo を前に付ける。
func ClosingRefs(kind, repo, body string) []string {
	for _, re := range []*regexp.Regexp{bodyFence, bodyComment, bodyCode, bodyQuote} {
		body = re.ReplaceAllLiteralString(body, "")
	}
	spec := closingClause[kind]
	var out []string
	for pos := 0; pos <= len(body); {
		loc := spec.start.FindStringIndex(body[pos:])
		if loc == nil {
			break
		}
		start, end := pos+loc[0], pos+loc[1]
		prev, n := utf8.DecodeLastRuneInString(body[:start])
		refs := [][]int(nil)
		if before(prev, n > 0) {
			refs = spec.refsAt(body, end)
		}
		if len(refs) == 0 {
			_, step := utf8.DecodeRuneInString(body[start:])
			pos = start + max(step, 1)
			continue
		}
		for _, m := range refs {
			path, num := repo, ""
			if n := closingRef.Group(body, m, "urlnum"); n != "" {
				path = closingRef.Group(body, m, "urlrepo")
				num = n
			} else {
				num = closingRef.Group(body, m, "num")
				if r := closingRef.Group(body, m, "repo"); r != "" {
					path = r
				}
			}
			out = append(out, path+"#"+num)
		}
		pos = refs[len(refs)-1][1]
	}
	return out
}

// ClosesIssue は、ホストの種類 kind の書き方で本文が repo の issue 番号 issue を閉じるか（リポジトリの名前は大文字小文字を
// 区別しない）。
func ClosesIssue(kind, repo string, issue int, body string) bool {
	want := pathcase.Fold(repo + "#" + strconv.Itoa(issue))
	for _, ref := range ClosingRefs(kind, repo, body) {
		if pathcase.Fold(ref) == want {
			return true
		}
	}
	return false
}
