package useronly

import (
	"regexp"
	"strings"
)

// 表から組む式。Go の regexp（RE2）で読めるように、先読み・後読みは書かない。前後の字の条件は、式の中で前後の 1 字を
// 読む形か、後ろに続く形を数え上げた形で書く。

func alt(words []string) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = regexp.QuoteMeta(w)
	}
	return strings.Join(out, "|")
}

// 免除の理由になるのは、単独の語として現れた `--preview` だけ。前は生の空白、後ろは空白か区切りか行末。
// 区切りに `;` `&` `|` と改行も見るのは、PowerShell の生の文字列（Sep が入らない）で、後ろのコマンドの
// `--preview` が前のコマンドの `--agree` を免除しないため。語の中の目印（引用がつないだ空白）もまたがない。
// またぐと `ccnavi --agree x "a --preview"` の `--preview` が免除の理由になる。`--reason=--preview`・
// `--preview=x`・`x--preview` も免除しない（実行ファイルは `--agree` を走らせる）。
//
// 式では、オプションの後ろから最初の区切りまで（尾）を読み、尾の語（空白で区切った語）に、前を空白に挟まれた
// 単独の `--preview` が無いことを言う。尾の最初の語は前が空白でないので免除にならない。尾が目印（`\x01`）で
// 終わるときの最後の `--preview` は、目印の向こうの字とつながるので免除にならない。
const (
	// tailStops は尾を終わらせる字（コマンドの切れ目・語の中の切れ目・シェルの区切り・改行）。
	tailStops = `\x00\x01;&|\r\n`
	// tailWord は尾の語の字（空白と尾の終わりの字を除く）。
	tailWord = `[^ \t` + tailStops + `]`
	// previewOnly は免除の理由になる語。
	previewOnly = `--preview`
)

// notPreviewWord は `--preview` ちょうどでない、空でない語。語の頭から見て、`--preview` の接頭辞をたどったあとに、
// 次の字が違う（以降は何でもよい）か、接頭辞だけで終わるか、`--preview` のあとに字が続く語。
func notPreviewWord() string {
	var parts []string
	for k := 0; k < len(previewOnly); k++ {
		c := regexp.QuoteMeta(previewOnly[k : k+1])
		if previewOnly[k] == '-' {
			c = `\-`
		}
		parts = append(parts, regexp.QuoteMeta(previewOnly[:k])+`[^ \t`+tailStops+c+`]`+tailWord+`*`)
		if k > 0 {
			parts = append(parts, regexp.QuoteMeta(previewOnly[:k]))
		}
	}
	parts = append(parts, regexp.QuoteMeta(previewOnly)+tailWord+`+`)
	return `(?:` + strings.Join(parts, "|") + `)`
}

// notPreview はオプションの後ろに付ける尾。`--preview` が単独の語として並ばない尾を、最初の区切りの字まで読む。
func notPreview() string {
	words := tailWord + `*(?:[ \t]+(?:` + notPreviewWord() + `)?)*`
	return `(?:` + words + `(?:[;&|\r\n\x00]|\z|\x01)|` + words + `[ \t]+` + regexp.QuoteMeta(previewOnly) + `\x01)`
}

// cliForms は実行ファイルを直に呼ぶ形のうち、オプションとサブコマンドの部分（`launcher` の後ろに続ける）。
// tail は previewExempt のオプションにだけ付ける（notPreview）。承認を行う `--yes` は独立した枝で、必ず照合する。
func cliForms(tail string) string {
	var parts, exempt []string
	for _, f := range flags {
		if f.cli && f.previewExempt && f.where == "" {
			exempt = append(exempt, f.name)
		}
	}
	for _, f := range flags {
		if !f.cli || f.where != "" {
			continue
		}
		if f.previewExempt {
			if f.name == exempt[0] {
				parts = append(parts, `(?:`+alt(exempt)+`)\b`+tail)
			}
			continue
		}
		parts = append(parts, regexp.QuoteMeta(f.name)+`\b`)
	}
	for _, s := range subs {
		// サブコマンドの前の `--`（`ticket -- finish`）は、実行ファイルがオプションの終わりとして読み飛ばす。
		parts = append(parts, `\b(?:`+strings.Join(s.groups, "|")+`)\s+(?:--\s+)?(?:`+strings.Join(s.names, "|")+`)\b`)
	}
	return "(?:" + strings.Join(parts, "|") + ")"
}

// scriptForms はユーザ専用の sh（`ccnavi-user-*.sh`）を、引数に依らずコマンドの位置で止める式。
// 名前がコマンド行のどこにあっても止める検査は HumanPathForm が受け持つ。
func scriptForms() string {
	return `(^|\x00|[;&|]\s*)((sh|bash)(\s+-\S+)*\s+)?\S*` + regexp.QuoteMeta(UserScriptPrefix) + `[\w-]+\.sh\b`
}

// wordPattern は単独の語（前後が語を作る字・`-` でない）。当たりの範囲は `core`。
func wordPattern(words []string) string {
	return `(?:^|[^\w-])(?P<core>(?:` + alt(words) + `))(?:[^\w-]|$)`
}

func agentScriptForms() string { return `ccnavi-(?:` + strings.Join(agentScripts, "|") + `)\.sh` }

// holdExemptForms は止めている間も通す `ccnavi-…sh` の部分。エージェントの 3 本と、起動の sh の資料の引き。
func holdExemptForms() string {
	return `(?:` + agentScriptForms() + `|ccnavi-launcher\.sh\s+(?:` + alt(holdExemptLauncherFlags) + `))`
}

// wrapperSkip はラッパーのオプションを読み飛ばす部分。値は付けなくても読む。空の引用符で値を空にした形（`--root ""`）は、
// hook が読む前に引用符ごと消えて `--root user agree` に見えるので、`user` を値と読んで入口を見逃さないため。
func wrapperSkip() string {
	value := `(?:"[^"]*"|'[^']*'|\S+)`
	return `(?:(?:` + alt(wrapperOptions) + `)(?:=\S*|\s+` + value + `)?\s+)*`
}

// userEntryForms は `user` の入口の部分（`launcher` の後ろに続ける）。`--` を挟んだ形も止める（実行ファイルは
// 断るが、止める側に倒す）。excluding は別の deny が止める操作（prune はコアのファイルの保護の設定に従う）。
func userEntryForms(excluding string) string {
	rest := ""
	if excluding != "" {
		rest = notFollowedByWord(`\s+`, excluding)
	}
	return `\s+` + wrapperSkip() + `(?:--\s+)?` + userWord + `\b` + rest
}

// userVerbForms は `user <verb>` の形（`--` は読み飛ばさない）。
func userVerbForms(verb string) string {
	return `\s+` + wrapperSkip() + `(?:--\s+)?` + userWord + `\s+` + regexp.QuoteMeta(verb) + `\b`
}

// userScriptPattern はユーザ専用の sh の名前（前が語を作る字・`-` でない）。当たりの範囲は `core`。
func userScriptPattern() string {
	return `(?:^|[^\w-])(?P<core>` + regexp.QuoteMeta(UserScriptPrefix) + `[\w-]+\.sh)`
}

// notAhead は、続きが「word のあとに more の字が来ない」形で始まらないこと（続きの字を数え上げて書く）。続きが尽きるか、
// word と違う字が来るか、word の後ろに more の字がつながるか。word（に more が続かない形）で始まる続きは入らない。
func notAhead(word, more string) string {
	var parts []string
	for k := 0; k < len(word); k++ {
		parts = append(parts, regexp.QuoteMeta(word[:k])+`(?:\z|[^`+regexp.QuoteMeta(word[k:k+1])+`])`)
	}
	parts = append(parts, regexp.QuoteMeta(word)+more)
	return `(?:\z|` + strings.Join(parts, "|") + `)`
}

// notFollowedByWord は、空白（lead）に続く語 word（ASCII の語の境界で終わる）が続かない形（`user` の後ろが `prune` でない）。
// 続きが尽きるか、空白でない字が来るか、空白が続いたあとに word でない続きが来る。
func notFollowedByWord(lead, word string) string {
	return `(?:\z|[^\s]|` + lead + notAhead(word, `[A-Za-z0-9_]`) + `)`
}
