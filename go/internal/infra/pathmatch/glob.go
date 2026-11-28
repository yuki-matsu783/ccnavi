package pathmatch

import (
	"regexp"
	"strings"
)

// AnySeparator はどちらの区切り（"/" と "\"）にも当たる式。"/" と書いた glob を "\" にも当て、組み込みの保護の式も
// これで区切りをつなぐ（ルールは 1 回書いて、どの機械でも同じ意味にする）。
const AnySeparator = `[\\/]`

// TranslateGlob は glob を Go の regexp（RE2）で読める式にし、"/" を両方の区切りに当てる。
// fnmatch の読み方（`*` は区切りも含めて何にでも、`?` は 1 字、`[...]`・`[!...]` は文字クラス）で、文字列全体に当たる形
// （末尾は `\z`）。先頭の `^` は呼び手が付ける。
// 文字クラスの外の "/" は AnySeparator に置き換え、"/" を含む文字クラス（`[a/b]`・`[!/]`）には "\" も加える。
func TranslateGlob(glob string) string { return translate([]rune(glob), true) }

// TranslateFnmatch は fnmatch の読み方のまま（"/" は "/" にだけ当たる）。区切りを "/" にそろえたパスに当てる呼び手が使う。
func TranslateFnmatch(glob string) string { return translate([]rune(glob), false) }

// star は翻訳の途中で `*` の位置を表す印。
const star = "\x00*"

// nothing は何にも当たらない式（中身が空の文字クラス）。RE2 に空の否定先読みは無い。
const nothing = `[^\x00-\x{10FFFF}]`

func translate(pat []rune, anySep bool) string {
	var res []string
	n := len(pat)
	for i := 0; i < n; {
		c := pat[i]
		i++
		switch c {
		case '*':
			if len(res) == 0 || res[len(res)-1] != star {
				res = append(res, star)
			}
		case '?':
			res = append(res, ".")
		case '[':
			j := i
			if j < n && pat[j] == '!' {
				j++
			}
			if j < n && pat[j] == ']' {
				j++
			}
			for j < n && pat[j] != ']' {
				j++
			}
			if j >= n {
				res = append(res, `\[`)
				break
			}
			class := classOf(pat, i, j)
			if anySep && strings.HasPrefix(class, "[") && strings.Contains(class, "/") {
				class = class[:len(class)-1] + `\\]`
			}
			res = append(res, class)
			i = j + 1
		case '/':
			if anySep {
				res = append(res, AnySeparator)
			} else {
				res = append(res, "/")
			}
		default:
			res = append(res, regexp.QuoteMeta(string(c)))
		}
	}
	return join(res)
}

// classOf は glob の `[...]`（pat[i:j] が中身）を文字クラスにする。範囲の逆順（`[z-a]`）は fnmatch と同じに、
// 前の範囲の終わりが次の範囲の始まりより大きければ畳む。
func classOf(pat []rune, i, j int) string {
	var stuff string
	if !containsRune(pat[i:j], '-') {
		stuff = strings.ReplaceAll(string(pat[i:j]), `\`, `\\`)
	} else {
		var chunks []string
		k := i + 1
		if pat[i] == '!' {
			k = i + 2
		}
		for {
			k = indexRune(pat, '-', k, j)
			if k < 0 {
				break
			}
			chunks = append(chunks, string(pat[i:k]))
			i = k + 1
			k += 3
		}
		if chunk := string(pat[i:j]); chunk != "" {
			chunks = append(chunks, chunk)
		} else {
			chunks[len(chunks)-1] += "-"
		}
		for k := len(chunks) - 1; k > 0; k-- {
			prev, cur := []rune(chunks[k-1]), []rune(chunks[k])
			if prev[len(prev)-1] > cur[0] {
				chunks[k-1] = string(prev[:len(prev)-1]) + string(cur[1:])
				chunks = append(chunks[:k], chunks[k+1:]...)
			}
		}
		for idx, chunk := range chunks {
			chunks[idx] = strings.ReplaceAll(strings.ReplaceAll(chunk, `\`, `\\`), "-", `\-`)
		}
		stuff = strings.Join(chunks, "-")
	}
	// RE2 は `[:alpha:]` を名前つきのクラスと読むので、`[` は 1 つずつ逃がす。
	stuff = strings.ReplaceAll(stuff, "[", `\[`)
	switch {
	case stuff == "":
		return nothing
	case stuff == "!":
		return "."
	case stuff[0] == '!':
		stuff = "^" + stuff[1:]
	case stuff[0] == '^':
		stuff = `\` + stuff
	}
	return "[" + stuff + "]"
}

// join は翻訳した断片をつなぐ。`*` は文字列全体に当たる形のまま、どこまでも読む。
func join(parts []string) string {
	var b strings.Builder
	i, n := 0, len(parts)
	for i < n && parts[i] != star {
		b.WriteString(parts[i])
		i++
	}
	for i < n {
		i++ // star
		if i == n {
			b.WriteString(".*")
			break
		}
		var fixed strings.Builder
		for i < n && parts[i] != star {
			fixed.WriteString(parts[i])
			i++
		}
		if i == n {
			b.WriteString(".*" + fixed.String())
		} else {
			b.WriteString(".*?" + fixed.String())
		}
	}
	return `(?s:` + b.String() + `)\z`
}

func containsRune(s []rune, r rune) bool { return indexRune(s, r, 0, len(s)) >= 0 }

func indexRune(s []rune, r rune, from, to int) int {
	for k := max(from, 0); k < to && k < len(s); k++ {
		if s[k] == r {
			return k
		}
	}
	return -1
}
