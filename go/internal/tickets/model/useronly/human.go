package useronly

import (
	"regexp"
	"strings"
	"unicode"

	"ccnavi/internal/infra/config"
	"ccnavi/internal/infra/env"
	"ccnavi/internal/infra/ospath"
	"ccnavi/internal/infra/shell"
	"ccnavi/internal/infra/textutil"
	"ccnavi/internal/policy/texts"
)

// HumanPathForm が見るのは、hook のほかに保護が無いユーザの判断の形。
//
//  1. ターミナル要求を切る形（環境変数と `--guard-ticket-approval`）。切れなければ、ターミナルが無い
//     エージェントは実行ファイルの側で止まる
//  2. ボードの経路の形。`--yes` はターミナルを求めないので、ここが唯一の保護になる
//
// 実行ファイルを呼ぶ表記は追い切れない（`uv run -m ccnavi`、名前を変えたコピー、`awk` の `system()`、
// `python -c` に引数のリストで渡す形）。だからコマンドの位置は見ず、引用符と `\` を除いた生の文字列の全体から
// 探す（`--y""es`・`"--yes"` を同じに読む）。外すのは、並んだコマンドが全部、表示・検索・閲覧の道具のときだけ。

// HumanKind は HumanPathForm が見つけた形の種類。
type HumanKind string

const (
	humanNone       HumanKind = ""
	humanGuardOff   HumanKind = "guard-off"
	humanUserScript HumanKind = "user-script"
	humanBoard      HumanKind = "board"
	// humanExpanded は `user` の語と、展開を含む `--` の語が並ぶ形。
	humanExpanded HumanKind = "expanded"
)

const guardName = env.GuardTicketApproval

var (
	// guardBraced・guardBare は変数を読むだけの形（`${X}`・`${env:X}` と `$X`・`$env:X`）の変数の部分。後ろに代入が続けば
	// 読むだけではない（assigned）。`$X` の名前に字が続く形は別の名前（`$X_2`・`${X}`）。
	guardBraced  = regexp.MustCompile(`(?i)^\$\{(?:env:)?` + guardName + `\}`)
	guardBare    = regexp.MustCompile(`(?i)^\$(?:env:)?` + guardName)
	assigned     = regexp.MustCompile(`^\s*[:+]?=`)
	nameMore     = regexp.MustCompile(`^[A-Za-z0-9_}]`)
	guardMention = compile(`(?:^|[^A-Za-z0-9_])(?P<core>`+guardName+`)(?:[^A-Za-z0-9_]|$)`, true)
	// guardExpandedName は `CCNAVI_` で始まる名前の途中に展開が混じる形（`CCNAVI_GUARD_TICKET_${X}APPROVAL=…`）。
	// 実行の時点でターミナル要求を切る変数の名前になりうる。前が `$`・`{` の形は変数を読むだけなので数えない。
	guardExpandedName = compile(`(?:^|[^A-Za-z0-9_${])(?P<core>CCNAVI_[A-Za-z0-9_]*[$`+"`])", true)
	// expandedOption は展開を含む `--` で始まる語（`--y${X}es`）。`user` の語が同じコマンド行にあれば止める。
	// 入口の表記と組み合わせの検査は、展開で組み立てた語を文字として読めないため（暫定の止めで、止める側に広い）。
	expandedOption = compile(`(?:^|[\s\x00;&|(])(?P<core>--[^\s\x00;&|]*[$`+"`])", false)
	// userAlone は単独の語の `user`（`user.email` や `--user` は数えない）。
	userAlone  = compile(`(?:^|[\s\x00;&|(=])`+userWord+`(?:[\s\x00;&|)]|$)`, true)
	guardFlag  = compile(`(?P<core>--guard-ticket-approval(?:\s*=\s*|\s+))`+notAhead("enable", `[\w-]`), true)
	boardRx    = buildBoardCombos()
	userScript = compile(userScriptPattern(), true)
)

// readAt は text の at から、変数を読むだけの形（`$X`・`${X}`・`$env:X`・`${env:X}`）があれば、その終わり（バイトの位置）。
// 後ろに代入（`=`・`:=`・`+=`）が続く形は読むだけではない。`$X` は名前に字（英数字・`_`・`}`）が続けば別の名前。
func readAt(text string, at int) (int, bool) {
	rest := text[at:]
	if loc := guardBraced.FindStringIndex(rest); loc != nil {
		end := at + loc[1]
		return end, !assigned.MatchString(text[end:])
	}
	if loc := guardBare.FindStringIndex(rest); loc != nil {
		end := at + loc[1]
		return end, !nameMore.MatchString(text[end:]) && !assigned.MatchString(text[end:])
	}
	return 0, false
}

// withoutGuardReads は変数を読むだけの形を、左から順に 1 回ずつ取り除いた文字列。取り除いたあとの文字列は読み直さない。
func withoutGuardReads(text string) string {
	var out strings.Builder
	copied := 0
	for at := 0; at < len(text); {
		if text[at] == '$' {
			if end, ok := readAt(text, at); ok {
				out.WriteString(text[copied:at])
				copied, at = end, end
				continue
			}
		}
		at++
	}
	out.WriteString(text[copied:])
	return out.String()
}

func buildBoardCombos() [][]rx {
	out := make([][]rx, len(boardCombos))
	for i, combo := range boardCombos {
		for _, g := range combo {
			out[i] = append(out[i], compile(wordPattern(names(anywhere, g)), true))
		}
	}
	return out
}

// readers は表示・検索・閲覧だけをする道具。コマンドを実行する機能か変数に書く機能があるもの（`sed` の `e`、
// `awk` の `system()`、`git` の別名、`xargs`、`find -exec`、`printf -v`）は入れない。
var readers = map[string]bool{
	"echo": true, "grep": true, "egrep": true, "fgrep": true, "rg": true, "cat": true,
	"less": true, "more": true, "head": true, "tail": true, "wc": true,
}

// 区切りとシェルの代入。どちらも ASCII だけを見るので RE2 で読む。
var (
	segmentSep     = regexp.MustCompile(`[;&|\n]+`)
	assignmentWord = regexp.MustCompile(`\A[A-Za-z_][A-Za-z0-9_]*\+?=`)
)

// lastPart は語の最後のパスの要素（`\` も区切りに読む）。
func lastPart(word string) string {
	word = strings.ReplaceAll(word, `\`, "/")
	return word[strings.LastIndex(word, "/")+1:]
}

// flat はコマンドの切れ目を改行に、語の中の切れ目を空白にする。ASCII でない空白（全角の空白など）も空白に直す
// （式の `\s` は ASCII の空白だけを読むので、ここでそろえて、空白で区切った形が抜けないようにする）。
func flat(subject string) string {
	subject = strings.ReplaceAll(strings.ReplaceAll(subject, shell.Sep, "\n"), shell.WordSep, " ")
	return strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII && unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, subject)
}

// dequoted は引用符とバックスラッシュを除いた文字列。分け書き（`--y""es`）と引用を同じに読む。
// keepTicks ならバッククォート（コマンド置換）は残す。展開の有無を見る検査が使う。
func dequoted(subject string, keepTicks bool) string {
	drop := `'"` + "`" + `\`
	if keepTicks {
		drop = `'"\`
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(drop, r) {
			return -1
		}
		return r
	}, flat(subject))
}

// onlyReaders は並んだコマンドが全部、表示・検索・閲覧の道具か。
func onlyReaders(text string) bool {
	for _, segment := range segmentSep.Split(text, -1) {
		words := ospath.Fields(segment)
		// 前置きの代入（`X=… cmd`）は飛ばす。代入そのものは別に見る。
		for len(words) > 0 && assignmentWord.MatchString(words[0]) {
			words = words[1:]
		}
		if len(words) == 0 {
			continue
		}
		name := strings.TrimSuffix(strings.ToLower(lastPart(words[0])), ".exe")
		if !readers[name] {
			return false
		}
	}
	return true
}

// commitMessages はコミットの文面（`git commit` / `ccnavi-git.sh commit` の `-m` / `--message` の値）。
// 文面は実行されないので探す対象から外す。コマンド置換を含む値は実行されるので外さない。読み切れなければ空。
func commitMessages(subject string) []string {
	var found []string
	for _, placed := range shell.PlacedCommands(subject, false) {
		words := placed.Words
		committing, gitLike := false, false
		for _, w := range words {
			committing = committing || w == "commit"
			if n := lastPart(w); n == "git" || n == config.GitWrapper {
				gitLike = true
			}
		}
		if !committing || !gitLike {
			continue
		}
		for i, word := range words {
			var value string
			switch {
			case (word == "-m" || word == "--message") && i+1 < len(words):
				value = words[i+1]
			case strings.HasPrefix(word, "--message="):
				_, value, _ = strings.Cut(word, "=")
			case strings.HasPrefix(word, "-m") && len(word) > 2 && !strings.HasPrefix(word, "--"):
				value = word[2:]
			default:
				continue
			}
			if !strings.Contains(value, "$(") && !strings.Contains(value, "`") {
				found = append(found, value)
			}
		}
	}
	return found
}

// HumanPathForm は hook のほかに保護が無いユーザの判断の形があれば、その種類と見つけた文字列を返す。
func HumanPathForm(subject string) (HumanKind, string) {
	// 引用符と `\` を除いた文字列を 2 通り作る（ticked は逆引用符も除く）。以降の検査はこの 2 通りに当てる。
	text := dequoted(subject, false)
	ticked := dequoted(subject, true)
	// `git commit -m` の本文は、人が書く説明で実行される語ではない。検査の対象から外す。
	for _, message := range commitMessages(subject) {
		text = strings.Replace(text, dequoted(message, false), " ", 1)
		ticked = strings.Replace(ticked, dequoted(message, true), " ", 1)
	}
	// 並んだコマンドが全部、表示・検索・閲覧の道具なら、入口の名前が出ていても実行ではないので通す。
	if onlyReaders(text) {
		return humanNone, ""
	}
	// 保護を外す指定（guard off）の形。読むだけの形を先に消してから探す。
	if found, ok := guardMention.text(withoutGuardReads(text)); ok {
		return humanGuardOff, found
	}
	if found, ok := guardExpandedName.text(ticked); ok {
		return humanGuardOff, found
	}
	if found, ok := guardFlag.text(text); ok {
		return humanGuardOff, ospath.Strip(found)
	}
	// ユーザ用スクリプトを直接呼ぶ形。
	if found, ok := userScript.text(text); ok {
		return humanUserScript, found
	}
	// ボードの経路の形。組の式が全部当たったときだけ、その形と見なす。
	for _, combo := range boardRx {
		var hits []string
		for _, x := range combo {
			found, ok := x.text(text)
			if !ok {
				break
			}
			hits = append(hits, found)
		}
		if len(hits) == len(combo) {
			return humanBoard, strings.Join(hits, " … ")
		}
	}
	// 展開で組み立てたオプション（`$X` など）で user の操作を指す形。展開前の語は分からないので止める側に倒す。
	if option, ok := expandedOption.first(ticked); ok && userAlone.search(ticked) {
		rest := string([]rune(ticked)[option.Start:])
		return humanExpanded, ospath.Fields(rest)[0]
	}
	return humanNone, ""
}

// 文面ファイルの識別子と欄。
const (
	textExpanded   = "DENY_TICKET_APPROVAL_CLI__EXPANDED"
	textBoard      = "DENY_TICKET_APPROVAL_CLI__BOARD"
	textUserScript = "DENY_TICKET_APPROVAL_CLI__USER_SCRIPT"
	textGuardOff   = "DENY_TICKET_APPROVAL_CLI__GUARD_OFF"
	valueFound     = "found"
)

// HumanMessage は HumanPathForm が見つけた形で止めた文。
func HumanMessage(root string, kind HumanKind, found string) string {
	values := texts.Values{valueFound: found}
	switch kind {
	case humanGuardOff:
		return texts.Say(root, textGuardOff, values, nil)
	case humanUserScript:
		return texts.Say(root, textUserScript, values, nil)
	case humanExpanded:
		return texts.Say(root, textExpanded, values, nil)
	}
	// 見つけた語から文の変種（承認・取り込み・via）を選ぶ。
	// 取り込みの形は、承認と残った指摘の対応方針の文に当たらない。
	lowered := textutil.Casefold(found)
	why := "approval"
	switch {
	case strings.Contains(lowered, "mirror"):
		why = "mirror"
	case strings.Contains(lowered, "handoff"):
		why = "handoff"
	case strings.HasPrefix(lowered, "--via"):
		why = "via"
	}
	return texts.Say(root, textBoard, values, texts.Variants{"why": why})
}
