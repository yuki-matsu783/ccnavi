package useronly

import (
	"regexp"
	"unicode/utf8"
)

// rx は固定の式 1 つ。search・text・first の呼び方で使えるようにした口である。
// 式は RE2 なので、先読み・後読みは書けない。前後の字の条件は、式の中で前後の 1 字を読む形に書き、
// 当たりの範囲は名前つきのグループ `core` で示す（前後の 1 字を含まない）。`core` が無ければ当たり全体。
type rx struct {
	re   *regexp.Regexp
	core int
}

// compile はこのビルドに書いた固定の式を組む（組めなければ起動の時点で panic）。ignoreCase なら大文字小文字を区別しない。
func compile(pattern string, ignoreCase bool) rx {
	if ignoreCase {
		pattern = "(?i)" + pattern
	}
	re := regexp.MustCompile(pattern)
	return rx{re, re.SubexpIndex("core")}
}

// found は当たった範囲（符号位置）と文字列。
type found struct {
	Start, End int
	text       string
}

// Text は当たった文字列。
func (f found) Text() string { return f.text }

func (x rx) search(s string) bool { return x.re.MatchString(s) }

// first は最初に当たった所（`core` の範囲）。位置は符号位置。
func (x rx) first(s string) (found, bool) {
	loc := x.re.FindStringSubmatchIndex(s)
	if loc == nil {
		return found{}, false
	}
	return x.at(s, loc), true
}

// at は当たりの位置の並び（FindStringSubmatchIndex の答え）から、`core` の範囲を取る。
func (x rx) at(s string, loc []int) found {
	from, to := loc[0], loc[1]
	if x.core > 0 && loc[2*x.core] >= 0 {
		from, to = loc[2*x.core], loc[2*x.core+1]
	}
	return found{utf8.RuneCountInString(s[:from]), utf8.RuneCountInString(s[:to]), s[from:to]}
}

// text は first の当たった部分。
func (x rx) text(s string) (string, bool) {
	f, ok := x.first(s)
	if !ok {
		return "", false
	}
	return f.text, true
}

// all は当たった所を全部返す（重ならない）。
func (x rx) all(s string) []found {
	var out []found
	for _, loc := range x.re.FindAllStringSubmatchIndex(s, -1) {
		out = append(out, x.at(s, loc))
	}
	return out
}

// matchAt は pos（符号位置）から始まる当たり。式の頭は `^` で固定して書く。
func (x rx) matchAt(s string, pos int) (found, bool) {
	skip := 0
	for range pos {
		_, n := utf8.DecodeRuneInString(s[skip:])
		skip += n
	}
	loc := x.re.FindStringSubmatchIndex(s[skip:])
	if loc == nil {
		return found{}, false
	}
	f := x.at(s[skip:], loc)
	f.Start += pos
	f.End += pos
	return f, true
}
