package branch

import (
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"ccnavi/internal/infra/config"
	"ccnavi/internal/infra/lookaround"
	"ccnavi/internal/infra/ospath"
	"ccnavi/internal/infra/pathcase"
	"ccnavi/internal/infra/textutil"
	"ccnavi/internal/infra/tree"
	"ccnavi/internal/policy/ctxfile"
)

// Kind は指定の種類。`ccnavi branches` の引数と JSON の kind、指定の記録（`<種類>:<番号>`）に出る。
type Kind string

const (
	issue Kind = "issue"
	mr    Kind = "mr"
)

const (
	// maxRefs は 1 回の依頼から拾う指定の上限。貼り付けた一覧から何十本も拾って指示を長くしない。
	maxRefs = 5
	// maxPrompt は依頼文のうち読む長さ（符号位置）。長いログで hook の判定の期限を使い切らないように頭だけを読む。
	maxPrompt = 20000
	// cssWindow は `#` の前を CSS の色として見る長さ。
	cssWindow = 40
)

// 依頼文の式。番号は 0 で始まらない（`#000`・`#012345` のような色や連番を読まない）。本文の形（語のあとの番号・
// `#N`・`!N`）は、番号の直後に行末・空白・句読点・閉じ括弧・助詞だけを許す（`手順#2を`・`issue 2つ目` を読まない）。
// `#N`・`!N` の直前は行頭・空白・開き括弧・引用符・読点・助詞だけ。URL は GitHub と GitLab の issues・pull・
// merge_requests で、前の 2 要素（owner/repo）をリポジトリの手がかりに残す。
//
// RE2 に先読み・後読みは無いので、前後の字の条件は式から外し、当たった位置の前後を Go で見る（lookaround の Before・After）。
const (
	numPattern     = `(?P<num>[1-9][0-9]{0,8})`
	bodyNumPattern = numPattern
)

// afterWords は番号の直後に許す語（助詞など）。
var afterWords = []string{"から", "まで", "だけ", "より", "って", "です"}

// numberEnds は番号の直後が、英数字・`_` でないか（URL の番号）。
func numberEnds(rest string) bool {
	r, n := utf8.DecodeRuneInString(rest)
	return n == 0 || !(r < utf8.RuneSelf && (r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)))
}

// bodyNumberEnds は番号の直後が、行末・空白・句読点・閉じ括弧・助詞のどれかか（本文の番号）。
func bodyNumberEnds(rest string) bool {
	r, n := utf8.DecodeRuneInString(rest)
	if n == 0 || unicode.IsSpace(r) || strings.ContainsRune(".,;:!?)]}\"'`"+")」』）、。！？：，．…"+"をのがにはでともへや", r) {
		return true
	}
	return slices.ContainsFunc(afterWords, func(w string) bool { return strings.HasPrefix(rest, w) })
}

// notWordBefore は直前が英数字・`_` でないか（語の頭）。
func notWordBefore(prev rune, ok bool) bool {
	return !ok || !(prev < utf8.RuneSelf && (prev == '_' || unicode.IsLetter(prev) || unicode.IsDigit(prev)))
}

// markBefore は直前が行頭・空白・開き括弧・引用符・読点・助詞か（`#N`・`!N` の頭）。
func markBefore(prev rune, ok bool) bool {
	return !ok || unicode.IsSpace(prev) || strings.ContainsRune("([（「『、。,\"'をのがにはでともへや", prev)
}

type pattern = lookaround.Pattern

func plain(expr string) pattern { return lookaround.Plain(expr) }

var (
	fencePattern      = plain("(?s)```.*?(?:```|\\z)")
	inlineCodePattern = plain("`[^`\\n]*`")
	urlIssuePattern   = pattern{Re: regexp.MustCompile(`(?:(?P<repo>[\w.-]{1,100}/[\w.-]{1,100})/)?(?:-/)?issues/` + numPattern), After: numberEnds}
	urlMRPattern      = pattern{Re: regexp.MustCompile(`(?:(?P<repo>[\w.-]{1,100}/[\w.-]{1,100})/)?(?:-/)?(?:pull|pulls|merge_requests)/` + numPattern), After: numberEnds}
	urlPattern        = plain(`https?://\S+`)
	wordIssuePattern  = pattern{Re: regexp.MustCompile(`(?i)issues?[ \t]*[:：#＃-]?[ \t]*` + bodyNumPattern), Before: notWordBefore, After: bodyNumberEnds}
	wordMRPattern     = pattern{Re: regexp.MustCompile(`(?i)(?:MR|PR|merge[ \t]+request|pull[ \t]+request|マージリクエスト|プルリクエスト|プルリク)` +
		`[ \t]*[:：#＃!-]?[ \t]*` + bodyNumPattern), Before: notWordBefore, After: bodyNumberEnds}
	hashPattern = pattern{Re: regexp.MustCompile(`[#＃]` + bodyNumPattern), Before: markBefore, After: bodyNumberEnds}
	bangPattern = pattern{Re: regexp.MustCompile(`!` + bodyNumPattern), Before: markBefore, After: bodyNumberEnds}
	// `#` の前がこれなら CSS の色として読む（`color: #333333`）。
	cssBeforePattern = regexp.MustCompile(`(?i)(?:color|background|border|fill|stroke|outline|shadow)[-a-z]*\s*:\s*$`)
	// ユーザの指定ではない文。貼り付けた内容・system-reminder・サブエージェントの報告の枠は閉じタグまで（閉じが
	// 無ければ末尾まで）。`[ccnavi]` で始まる通知は次の空行までの 1 段落。他のセッションからの通知は末尾まで。
	// 閉じタグは開きと同じ名前（RE2 に後方参照は無いので、名前ごとに書く）。
	noiseTagPattern     = plain(`(?is)<(?:` + noiseTag("pasted_content") + `|` + noiseTag("system-reminder") + `|` + noiseTag("agent-message") + `)`)
	noticePattern       = plain(`(?sm)^[ \t]*\[ccnavi\].*?(?:\n[ \t]*\n|\z)`)
	otherSessionPattern = plain(`(?is)Another Claude session sent a message.*\z`)
)

// noiseTag は枠の 1 種類（開きタグから、同じ名前の閉じタグか末尾まで）。
func noiseTag(name string) string {
	return name + `\b[^>]*>.*?(?:</` + name + `\s*>|\z)`
}

// Ref は依頼文の中の issue・MR の指定 1 つ。Repo は URL から読めたときの `owner/repo`（読めなければ空）。
type Ref struct {
	kind   Kind
	number int
	repo   string
}

// Label は指定の表示（`issue #152`・`MR !5（acme/w）`）。
func (r Ref) Label() string {
	mark, name := "#", "issue"
	if r.kind != issue {
		mark, name = "!", "MR"
	}
	out := name + " " + mark + strconv.Itoa(r.number)
	if r.repo != "" {
		out += "（" + r.repo + "）"
	}
	return out
}

func (r Ref) mark() string { return string(r.kind) + ":" + strconv.Itoa(r.number) }

// blank は当たった範囲を同じ長さ（符号位置）の空白に置き換える（位置は変えない）。
func blank(text string, patterns ...pattern) string {
	for _, p := range patterns {
		text = sub(p, text, func(found string) string { return strings.Repeat(" ", utf8.RuneCountInString(found)) })
	}
	return text
}

// sub は当たった所を repl の答えに置き換える。
func sub(p pattern, text string, repl func(found string) string) string {
	var out strings.Builder
	last := 0
	for _, loc := range p.Find(text) {
		out.WriteString(text[last:loc[0]])
		out.WriteString(repl(text[loc[0]:loc[1]]))
		last = loc[1]
	}
	out.WriteString(text[last:])
	return out.String()
}

// number は当たりの番号。
func number(p pattern, text string, loc []int) int {
	n, _ := strconv.Atoi(named(p, text, loc, "num"))
	return n
}

// named は当たりの名前つきグループの文字列（無ければ空）。
func named(p pattern, text string, loc []int, name string) string {
	return p.Group(text, loc, name)
}

// at は当たりの始まりの符号位置。
func at(text string, loc []int) int { return utf8.RuneCountInString(text[:loc[0]]) }

// PromptRefs は依頼文の中の issue・MR の指定。見つけた順に、同じ種類と番号は 1 つにまとめる。
func PromptRefs(text string) []Ref {
	if text == "" {
		return nil
	}
	space := func(string) string { return " " }
	body := blank(sub(inlineCodePattern, sub(fencePattern, textutil.Head(text, maxPrompt), space), space),
		noiseTagPattern, otherSessionPattern, noticePattern)
	type hit struct {
		at  int
		ref Ref
	}
	var found []hit
	for _, p := range []struct {
		re   pattern
		kind Kind
	}{{urlIssuePattern, issue}, {urlMRPattern, mr}} {
		for _, m := range p.re.Find(body) {
			found = append(found, hit{at(body, m), Ref{p.kind, number(p.re, body, m), named(p.re, body, m, "repo")}})
		}
	}
	// URL の中身を消してから語と記号を探す（`.../issues/152#issuecomment-1` を 2 度数えない）。
	rest := blank(body, urlPattern)
	for _, m := range wordIssuePattern.Find(rest) {
		found = append(found, hit{at(rest, m), Ref{kind: issue, number: number(wordIssuePattern, rest, m)}})
	}
	for _, m := range wordMRPattern.Find(rest) {
		found = append(found, hit{at(rest, m), Ref{kind: mr, number: number(wordMRPattern, rest, m)}})
	}
	// 語で読んだ分も消す（`PR #12` の `#12` を issue としても数えない）。
	rest = blank(rest, wordIssuePattern, wordMRPattern)
	for _, m := range bangPattern.Find(rest) {
		found = append(found, hit{at(rest, m), Ref{kind: mr, number: number(bangPattern, rest, m)}})
	}
	runes := []rune(rest)
	for _, m := range hashPattern.Find(rest) {
		start := at(rest, m)
		if cssBeforePattern.MatchString(string(runes[max(0, start-cssWindow):start])) {
			continue
		}
		found = append(found, hit{start, Ref{kind: issue, number: number(hashPattern, rest, m)}})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].at < found[j].at })
	var refs []Ref
	seen := map[string]int{}
	for _, h := range found {
		key := h.ref.mark()
		if at, ok := seen[key]; ok {
			// URL から読めたリポジトリの手がかりは残す。
			if h.ref.repo != "" && refs[at].repo == "" {
				refs[at] = h.ref
			}
			continue
		}
		seen[key] = len(refs)
		refs = append(refs, h.ref)
	}
	// `#5` と `!5` のように同じ番号が両方に出るのは普通（同じ MR を言い換えた）なので、そのまま並べる。
	return refs[:min(len(refs), maxRefs)]
}

// PromptContext は依頼文に issue・MR の指定があれば、`ccnavi-start.sh` で着手させる指示。無ければ空。チケット制御が
// disable なら出さない。同じ番号の案内は同じセッションで 1 回だけで、案内した番号はセッションごとの記録に残す
// （読めない・書けないときは案内する側に倒す）。すでにチケットに結び付く番号は、そのチケットのワークツリーで
// 続けるよう案内する。
func PromptContext(stderr io.Writer, conf *config.Settings, root, text, cwd, session string) string {
	if !conf.TicketsEnabled() {
		return ""
	}
	refs := PromptRefs(text)
	if len(refs) == 0 {
		return ""
	}
	told, remember := ctxfile.ToldRefs(stderr, conf.State, session)
	if remember {
		refs = slices.DeleteFunc(refs, func(r Ref) bool { return told[r.mark()] })
		if len(refs) == 0 {
			return ""
		}
	}
	var lines []string
	var free []Ref
	for _, r := range refs {
		if b := bound(conf, root, cwd, r); b != nil {
			lines = append(lines, boundLine(r, b))
			if remember {
				told[r.mark()] = true
			}
		} else {
			free = append(free, r)
		}
	}
	if len(free) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, startLines(conf, root, free)...)
	}
	if remember {
		for _, r := range free {
			told[r.mark()] = true
		}
		ctxfile.RememberRefs(stderr, conf.State, session, told)
	}
	return strings.Join(lines, "\n")
}

// boundTo は指定がすでに結び付いている先。
type boundTo struct {
	branch    string
	tickets   []string
	worktrees []string
}

// bound は指定がすでに結び付いている先。手元の候補（collect と同じ集め方）だけを見て、照合は厳密にする（issue は
// チケットの issue:、MR はチケットの mr: の一致。名前に番号を含むだけのブランチは数えない）。読めないときと、
// URL で別のリポジトリが示されているときは nil（案内する側に倒す）。
func bound(conf *config.Settings, root, cwd string, r Ref) *boundTo {
	if r.repo != "" {
		return nil
	}
	data, failed := collect(conf, root, cwd, r.kind, r.number, host{})
	if failed != "" {
		return nil
	}
	for _, c := range data.candidates {
		if slices.Contains(c.sources, sourceTicket) && len(c.tickets) > 0 {
			var links []string
			for _, t := range c.tickets {
				links = append(links, t.label())
			}
			return &boundTo{c.branch, links, c.worktrees}
		}
	}
	return nil
}

func boundLine(r Ref, b *boundTo) string {
	where := "そのチケットのワークツリーで続ける（ワークツリーはまだ無い。ccnavi-ticket.sh status でチケットの状態を確かめる）"
	if len(b.worktrees) > 0 {
		where = "そのチケットのワークツリー（" + strings.Join(b.worktrees, "・") + "）で続ける"
	}
	return "[ccnavi] 依頼の " + r.Label() + " は、すでに " + strings.Join(b.tickets, "・") + "（ブランチ " + b.branch + "）に" +
		"結び付いている。実装の依頼なら、" + where + "。--check を最初に打つ。" +
		"説明・調査だけなら、作業場所を変えずに答えてよい。"
}

// projectOfRepo は `owner/repo` を origin に持つ場所。ワークスペースなら空と真、プロジェクトならその名前と真、無ければ偽。
// origin のパスの最後の 2 要素を、大文字小文字を区別せずに比べる。
func projectOfRepo(conf *config.Settings, root, repo string) (string, bool) {
	want := pathcase.Fold(repo)
	if pathcase.Fold(tree.OriginRepo(tree.MainTree(root).Root)) == want {
		return "", true
	}
	for _, t := range tree.Projects(conf.Projects) {
		if pathcase.Fold(tree.OriginRepo(t.Root)) == want {
			return t.Project, true
		}
	}
	return "", false
}

func startLines(conf *config.Settings, root string, refs []Ref) []string {
	sh := config.ScriptCommand(root, config.StartWrapper)
	var labels, starts, notes []string
	for _, r := range refs {
		labels = append(labels, r.Label())
	}
	for _, r := range refs {
		where, known := "", true
		if r.repo != "" {
			where, known = projectOfRepo(conf, root, r.repo)
		}
		if !known {
			notes = append(notes, r.Label()+" のリポジトリ "+r.repo+" は projects/ の中に無い（まだ clone していない）。"+
				"ccnavi-start.sh は実行せず、clone が要ることをユーザに伝えて止まる。")
			continue
		}
		args := "--" + string(r.kind) + " " + strconv.Itoa(r.number)
		if r.repo == "" {
			starts = append(starts, "'"+sh+" "+args+"'")
			continue
		}
		args += " --repo " + r.repo
		// 実行する場所を絶対パスで名指しする（cwd がどこでも届く）。ワークスペースも同じ形。
		place := root
		if where != "" {
			place = ospath.Join(conf.Projects, where)
		}
		starts = append(starts, "'cd "+config.ShellPath(place)+" && "+sh+" "+args+"'")
	}
	lines := []string{"[ccnavi] 依頼に " + strings.Join(labels, "・") + " の指定がある。"}
	if len(starts) > 0 {
		lines = append(lines, "実装の依頼なら、着手前に '"+sh+" --check'、続けて "+strings.Join(starts, "・")+" を打ち、"+
			"出力の「次:」に従う。Draft MR とワークツリーができる。")
	}
	lines = append(lines, notes...)
	return append(lines, "調べ・質問に答えるだけなら、チケット作業にせずそのまま答えてよい。どちらか分からなければ、ユーザに聞く。")
}
