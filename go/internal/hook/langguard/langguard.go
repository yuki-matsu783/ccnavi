package langguard

import (
	"regexp"
	"strings"
	"unicode"

	"ccnavi/internal/infra/fsio"
	"ccnavi/internal/infra/hookio"
	"ccnavi/internal/infra/jsonobj"
	"ccnavi/internal/infra/ospath"
	"ccnavi/internal/infra/textutil"
	"ccnavi/internal/infra/untyped"
)

const (
	// minLatin は、英字がこの数に届かない本文は見ない（「OK」「Done」程度の短い返事）。
	minLatin = 25
	// minLatinMid は複数行の途中の報告を、minLatinMidLong は 1 行の途中の報告を見るのに要る英字の最小数。
	minLatinMid     = 60
	minLatinMidLong = 250
	// ratio は、英字の数が日本語の文字数のこの倍を超えたら英語主体とみなす。
	ratio = 3
	// headRunes は、挙げる箇所の頭から残す長さ（字数）。
	headRunes = 80
	// labelMid は途中の報告に付ける目印。
	labelMid = "（途中の報告）"

	// 会話の記録の末尾を読む量。ユーザの発言が見つかるまで広げる。
	tailFirst = 256 << 10
	tailLimit = 64 << 20
	tailGrow  = 4
)

// ignores は数えないもの。コードブロック・インラインコード・Markdown のリンク・URL・メールアドレス。
var ignores = []*regexp.Regexp{
	regexp.MustCompile("(?s)```.*?```"),
	regexp.MustCompile("`[^`\n]*`"),
	regexp.MustCompile(`\[[^\]]*\]\([^)]*\)`),
	regexp.MustCompile(`https?://\S+`),
	regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`),
	// パス（/ \ _ を含む語）とファイル名・識別子（stop.go のような、字の間に . を持つ語）。日本語の報告に混ざる分は英語として数えない。
	regexp.MustCompile(`\S*[/\\_]\S*|\w+\.\w+\S*`),
}

var fence = regexp.MustCompile("(?s)^```(?:json)?\\s*|\\s*```$")

// isJapanese は日本語の字か。長音符（サーバーの「ー」）と「々」は文字の種類が共通なので、別に足す。
func isJapanese(r rune) bool {
	return unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Han, r) || r == 'ー' || r == '々'
}

func isLatin(r rune) bool { return r < unicode.MaxASCII && unicode.IsLetter(r) }

// IsEnglish は、数えないものを除いた本文が英語主体かを判定する。英字が min 以上で、かつ日本語の文字数の ratio 倍を超えるとき真を返す。
func IsEnglish(text string, min int) bool {
	for _, p := range ignores {
		text = p.ReplaceAllString(text, "")
	}
	latin, ja := 0, 0
	for _, r := range text {
		switch {
		case isLatin(r):
			latin++
		case isJapanese(r):
			ja++
		}
	}
	return latin >= min && float64(latin) > float64(ja)*ratio
}

// looksLikeJSON は、本文が JSON の値そのもの（前後のコードフェンスは許す）か。
func looksLikeJSON(text string) bool {
	t := fence.ReplaceAllString(ospath.Strip(text), "")
	if t == "" || (t[0] != '[' && t[0] != '{') {
		return false
	}
	_, err := jsonobj.Loads(t)
	return err == nil
}

// isMidEnglish は途中の報告を判定する。1 行の前置きは見ず、複数行か長い段落だけを見る。
func isMidEnglish(text string) bool {
	lines := 0
	for _, l := range ospath.Splitlines(ospath.Strip(text)) {
		if ospath.Strip(l) != "" {
			lines++
		}
	}
	if lines >= 2 {
		return IsEnglish(text, minLatinMid)
	}
	return IsEnglish(text, minLatinMidLong)
}

// head は挙げる箇所の頭を返す。本文の最初に英語主体だった行を選び、無ければ最初の行にする。
func head(text, label string) string {
	lines := ospath.Splitlines(ospath.Strip(text))
	first := ""
	if len(lines) > 0 {
		first = lines[0]
	}
	for _, l := range lines {
		if IsEnglish(l, 1) {
			first = l
			break
		}
	}
	return label + textutil.Head(ospath.Strip(first), headRunes)
}

// isFinalEnglish は最終回答が英語主体か。JSON の値そのものの回答（スクリプトが読む出力）は見ない。
func isFinalEnglish(text string) bool {
	return IsEnglish(text, minLatin) && !looksLikeJSON(text)
}

func object(v any) *jsonobj.Object {
	o, _ := v.(*jsonobj.Object)
	return o
}

// isUserTurn はユーザが入力した発言か（ツール結果やメタ情報の user の行を除く）。
func isUserTurn(entry *jsonobj.Object) bool {
	if entry.String("type") != "user" {
		return false
	}
	switch content := object(entry.Value("message")).Value("content").(type) {
	case string:
		return true
	case []any:
		for _, c := range content {
			if object(c).String("type") == "tool_result" {
				return false
			}
		}
		return true
	}
	return false
}

// entries は会話の記録の最後のユーザの発言以降を、古い順に返す。読めなければ nil。
func entries(path string) []*jsonobj.Object {
	var rows []*jsonobj.Object
	_ = fsio.ScanTail(path, tailFirst, tailLimit, tailGrow, func(tail []byte, whole bool) bool {
		raw, _ := fsio.DecodeBytes(tail, fsio.Replace)
		rows = rows[:0]
		started := whole
		// 区切りは改行だけ（Splitlines は U+2028 などでも割り、JSON の行を壊す）。
		for _, line := range strings.Split(raw, "\n") {
			v, err := jsonobj.Loads(ospath.Strip(line))
			if err != nil || object(v) == nil {
				continue
			}
			e := object(v)
			// サブエージェントの行・メタ情報・圧縮の要約は、このターンの本文ではない。
			if untyped.Present(e.Value("isSidechain")) || untyped.Present(e.Value("isMeta")) || untyped.Present(e.Value("isCompactSummary")) {
				continue
			}
			if e.Value("type") == "system" && e.Value("subtype") == "compact_boundary" {
				rows, started = rows[:0], true
				continue
			}
			if isUserTurn(e) {
				rows, started = rows[:0], true
				continue
			}
			rows = append(rows, e)
		}
		return started
	})
	return rows
}

// passages は、ターンの記録から英語主体の箇所を頭の 1 行ずつ返す。最終回答は、最後のツール呼び出しより後の本文とする。
func passages(rows []*jsonobj.Object) []string {
	var final, hits []string
	for _, entry := range rows {
		if entry.String("type") != "assistant" {
			continue
		}
		blocks, _ := object(entry.Value("message")).Value("content").([]any)
		for _, b := range blocks {
			block := object(b)
			switch block.String("type") {
			case "tool_use":
				// 最終回答にならなかった本文は途中の報告として扱い、長いものだけ見る。
				for _, t := range final {
					if isMidEnglish(t) {
						hits = append(hits, head(t, labelMid))
					}
				}
				final = nil
			case "text":
				final = append(final, block.String("text"))
			}
		}
	}
	for _, t := range final {
		if isFinalEnglish(t) {
			hits = append(hits, head(t, ""))
		}
	}
	return hits
}

// Hits は Stop の入力から、このターンで英語主体だった箇所を頭の 1 行ずつ返す。該当がなければ空を返す。
func Hits(in hookio.Input) []string {
	msg := in.LastAssistantMessage
	var hits []string
	if in.TranscriptPath != "" {
		hits = passages(entries(in.TranscriptPath))
	}
	if isFinalEnglish(msg) {
		if first := head(msg, ""); !contains(hits, first) {
			hits = append(hits, first)
		}
	}
	return hits
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Quoted は、挙げる箇所を文面に差し込む 1 つの文字列にまとめる。最大 5 件まで、「」で囲んで並べる。
func Quoted(hits []string) string {
	var b strings.Builder
	for _, h := range hits[:min(len(hits), 5)] {
		b.WriteString("「" + h + "」")
	}
	return b.String()
}
