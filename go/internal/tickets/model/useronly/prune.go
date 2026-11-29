package useronly

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ccnavi/internal/infra/ospath"
	"ccnavi/internal/infra/textutil"
	"ccnavi/internal/policy/rules"
	"ccnavi/internal/policy/texts"
)

// PruneForm が見るのは、記録と state を消す `ccnavi --prune`（`--preview` の無い形）。チケット制御とターミナル
// 要求を切る設定に依らず、組み込みの deny で止める。実行ファイルのターミナル要求は、擬似ターミナル
// （`script -qc '…' /dev/null`）でも、ターミナル要求を切る変数を前に並べても抜けられ、しきい値の環境変数を
// 0 に近づければ自分の呼び出しの記録を消せるため。
//
// 見るのは HumanPathForm と同じく、引用符と `\` を除いた生の文字列（実行役の越しでも同じ文字列が残る）。
// コマンドの切れ目の中に ccnavi の名前（語の終わりで閉じた形）と単独の語の `--prune` が並べば止める
// （`git fetch --prune` は名前を含まないので当たらない）。免除は `--preview` が `--prune` の隣に、引用を
// またがずに単独の語として並んだ形だけ。どこかの `--preview` で免除すると、`bash -c "ccnavi --prune" x
// --preview` のように実行役の引数で免除が成立する。

// Code と組み込みのルールの id。
const (
	CodeTicketApproval   = "DENY_TICKET_APPROVAL_CLI"
	TicketApprovalRuleID = rules.ReservedIDPrefix + "guard-ticket-approval"
	CodeRecordsPrune     = "DENY_RECORDS_PRUNE"
	RecordsPruneRuleID   = rules.ReservedIDPrefix + "guard-records-prune"
	textRecordsPrune     = CodeRecordsPrune
	textTicketApproval   = "RULE_GUARD_TICKET_APPROVAL"
	pruneVerb            = "prune"
)

// ccnavi の名前（語の終わりで閉じた形）。実行ファイルのパスの名前は呼び出しごとに足す。
const pruneNames = `ccnavi(?:\.exe)?|ccnavi-launcher\.sh`

var (
	pruneName    = compile(`(?P<core>`+pruneNames+`)\s`, true)
	pruneFlag    = names("", groupPrune)[0]
	userPruneRx  = compile(`^`+userVerbForms(pruneVerb), true)
	pruneSegment = compile(`[^;&|\n]+`, false)
)

// unquotedMarks は引用符とバックスラッシュを除いた文字列（符号位置の並び）と、除いた場所（除いた後の位置）。
func unquotedMarks(subject string) ([]rune, map[int]bool) {
	var out []rune
	cuts := map[int]bool{}
	for _, ch := range flat(subject) {
		if strings.ContainsRune(`'"`+"`"+`\`, ch) {
			cuts[len(out)] = true
			continue
		}
		out = append(out, ch)
	}
	return out, cuts
}

func namesFor(binPath string) rx {
	base := ospath.Basename(strings.ReplaceAll(binPath, `\`, "/"))
	if base == "" {
		return pruneName
	}
	return compile(`(?P<core>`+pruneNames+`|`+regexp.QuoteMeta(base)+`)\s`, true)
}

// PruneForm は記録を消す `ccnavi --prune`（`--preview` の無い形）があれば、見つけた文字列。無ければ空。
func PruneForm(subject, binPath string) string {
	runes, cuts := unquotedMarks(subject)
	text := string(runes)
	if !strings.Contains(text, pruneFlag) || onlyReaders(text) {
		return ""
	}
	names := namesFor(binPath)
	for _, seg := range pruneSegment.all(text) {
		found, ok := names.first(seg.Text())
		if !ok {
			continue
		}
		for _, word := range wordsIn([]rune(text), pruneFlag, seg.Start+found.End, seg.End) {
			if !previewed([]rune(text), cuts, word[0], word[1]) {
				return pruneFlag
			}
		}
	}
	return ""
}

// UserPruneForm は `ccnavi user prune` があれば、見つけた文字列。無ければ空。入口の位置の規則は他の `user` の
// 操作と同じで、止める設定だけが違う。
func UserPruneForm(subject, binPath string) string {
	runes, _ := unquotedMarks(subject)
	text := string(runes)
	if !strings.Contains(textutil.Casefold(text), pruneVerb) || onlyReaders(text) {
		return ""
	}
	names := namesFor(binPath)
	for _, seg := range pruneSegment.all(text) {
		segment := seg.Text()
		found, ok := names.first(segment)
		if !ok {
			continue
		}
		if verb, ok := userPruneRx.matchAt(segment, found.End); ok {
			return ospath.Strip(verb.Text())
		}
	}
	return ""
}

// previewed は `--prune`（start から end）の隣に、単独の語の `--preview` が引用をまたがずに並ぶか。
func previewed(text []rune, cuts map[int]bool, start, end int) bool {
	if after, ok := previewAfter(text, end); ok {
		crossed := false
		for i := end; i < after; i++ {
			crossed = crossed || cuts[i]
		}
		if !crossed {
			return true
		}
	}
	before, ok := previewBefore(text, start)
	if !ok {
		return false
	}
	for i := before + utf8.RuneCountInString(optPreview); i <= start; i++ {
		if cuts[i] {
			return false
		}
	}
	return true
}

// 語の前後の字は、前も後ろも空白か、文字列の端か（後ろは end で切る。前は end の外も見る）。
func isSpace(r rune) bool { return unicode.IsSpace(r) }

// wordsIn は text の [from, to) にある、単独の語 word（前が空白か頭、後ろが空白か to）の範囲（符号位置の [始め, 終わり]）。
func wordsIn(text []rune, word string, from, to int) [][2]int {
	target := []rune(word)
	var out [][2]int
	for at := from; at+len(target) <= to; at++ {
		if !slices.Equal(text[at:at+len(target)], target) {
			continue
		}
		end := at + len(target)
		if (at == 0 || isSpace(text[at-1])) && (end == to || isSpace(text[end])) {
			out = append(out, [2]int{at, end})
			at = end - 1
		}
	}
	return out
}

// previewAfter は end の後ろに、空白（` `・タブ）をはさんで単独の語 `--preview` が並ぶか。並べば、その語の終わり。
// 語の後ろは、空白かシェルの区切り（`;`・`&`・`|`）か文字列の終わり。
func previewAfter(text []rune, end int) (int, bool) {
	at := end
	for at < len(text) && (text[at] == ' ' || text[at] == '\t') {
		at++
	}
	word := []rune(optPreview)
	if at == end || at+len(word) > len(text) || !slices.Equal(text[at:at+len(word)], word) {
		return 0, false
	}
	stop := at + len(word)
	if stop < len(text) && !isSpace(text[stop]) && !strings.ContainsRune(";&|", text[stop]) {
		return 0, false
	}
	return stop, true
}

// previewBefore は start の手前に、単独の語 `--preview` と空白（` `・タブ）だけが並んで start に届く形があれば、その語の始め
// （いちばん前のもの）。語の前は空白か頭。空白のあとの末尾の改行 1 字は許す。
func previewBefore(text []rune, start int) (int, bool) {
	word := []rune(optPreview)
	for at := 0; at+len(word) < start; at++ {
		if !slices.Equal(text[at:at+len(word)], word) || (at > 0 && !isSpace(text[at-1])) {
			continue
		}
		rest := at + len(word)
		blanks := rest
		for blanks < start && (text[blanks] == ' ' || text[blanks] == '\t') {
			blanks++
		}
		if blanks == rest {
			continue
		}
		if blanks == start || (blanks == start-1 && text[blanks] == '\n') {
			return at, true
		}
	}
	return 0, false
}

// PruneMessage は `--prune` で止めた文。
func PruneMessage(root string) string { return texts.Say(root, textRecordsPrune, texts.Values{}, nil) }
