// Package textutil は文字列の小さな道具。Unicode の正規化・比べ用の畳み込み・幅、空でない文のつなぎ、先頭 n 字、
// ASCII の数字と語の字の判定、3 桁区切りを持つ。値の型を知らない（型の無い値は untyped が受け持つ）。
package textutil

import (
	"strconv"
	"strings"
	"unicode"
)

// Head は先頭 n 字（符号位置で数える）。n が長さ以上なら s のまま。
func Head(s string, n int) string {
	i := 0
	for k := range s {
		if i == n {
			return s[:k]
		}
		i++
	}
	return s
}

// IsASCIIDigits は ASCII の数字だけの並びか。空なら偽。全角などの数字は数字と読まない。
func IsASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// IsWord は語を作る 1 文字（文字・数字・"_"）か。
func IsWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

// Grouped は 3 桁ごとに "," を入れた 10 進。
func Grouped(n int) string {
	digits := strconv.Itoa(n)
	sign := ""
	if rest, ok := strings.CutPrefix(digits, "-"); ok {
		sign, digits = "-", rest
	}
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return sign + b.String()
}
