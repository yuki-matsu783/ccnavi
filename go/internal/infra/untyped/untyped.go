// Package untyped は、YAML や JSON から読んだ型の無い値（nil・bool・int・*big.Int・float64・string・[]byte・[]any・順序つきの map）を
// 文に埋める形にして、書かれているかを見る。設定は読み込むところで型付きの struct に変換し、ここは型を決めきれない欄
// （記録の欄・フロントマターの値・エラー文に引く書かれた値）にだけ使う。型を決められる所では型で読む。
package untyped

import (
	"fmt"
	"iter"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
)

// Items は順序つきの map。yaml.Map と jsonobj.Object が満たす。
type Items interface {
	Len() int
	All() iter.Seq2[any, any]
}

// shower は Show の形を自分で持つ値（日付・組・集合など）。
type shower interface {
	Show() string
}

// texter は Text が Show と違う値（日付など）。
type texter interface {
	Text() string
}

// Show は値をエラー文などに示す形にする。文字列は ' で囲み、nil は None、真偽は True・False、列は [..]、map は {..}。
func Show(v any) string {
	var b strings.Builder
	writeShow(&b, v)
	return b.String()
}

// Text は値を文に埋める形にする。文字列はそのまま、ほかは Show と同じ（日付などは Text）。
func Text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case texter:
		return x.Text()
	}
	return Show(v)
}

// Present は欄に値が書かれているか。nil・false・0・空の文字列・空の列・空の map は書かれていないとみなす。
func Present(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int:
		return x != 0
	case int64:
		return x != 0
	case *big.Int:
		return x.Sign() != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case []byte:
		return len(x) > 0
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	case Items:
		return x.Len() > 0
	case interface{ Len() int }:
		return x.Len() > 0
	}
	return true
}

// Flag は真偽の欄が true か。bool 以外（文字列・数・null）は偽。
func Flag(v any) bool {
	b, _ := v.(bool)
	return b
}

// Int は整数の欄の値。int・int に収まる *big.Int・整数の値の float64 だけを読み、文字列・真偽・小数は読まない。
func Int(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case *big.Int:
		if x.IsInt64() && x.Int64() >= math.MinInt && x.Int64() <= math.MaxInt {
			return int(x.Int64()), true
		}
	case float64:
		if x == math.Trunc(x) && x >= math.MinInt && x < math.MaxInt {
			return int(x), true
		}
	}
	return 0, false
}

// IsInt は整数の欄が n か。Int で読めない値は等しくない。
func IsInt(v any, n int) bool {
	got, ok := Int(v)
	return ok && got == n
}

func writeShow(b *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("None")
	case bool:
		if x {
			b.WriteString("True")
		} else {
			b.WriteString("False")
		}
	case int:
		b.WriteString(strconv.Itoa(x))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case *big.Int:
		b.WriteString(x.String())
	case float64:
		b.WriteString(Float(x))
	case string:
		b.WriteString(Quote(x))
	case []byte:
		b.WriteString(bytes(x))
	case []string:
		b.WriteByte('[')
		for i, s := range x {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(Quote(s))
		}
		b.WriteByte(']')
	case []any:
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteString(", ")
			}
			writeShow(b, item)
		}
		b.WriteByte(']')
	case shower:
		b.WriteString(x.Show())
	case Items:
		b.WriteByte('{')
		i := 0
		for k, item := range x.All() {
			if i > 0 {
				b.WriteString(", ")
			}
			writeShow(b, k)
			b.WriteString(": ")
			writeShow(b, item)
			i++
		}
		b.WriteByte('}')
	default:
		fmt.Fprint(b, x)
	}
}

// Float は小数を示す。指数は 1e-4 未満か 1e16 以上で使い、整数の値には ".0" を付ける。
func Float(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	sci := strconv.FormatFloat(f, 'e', -1, 64)
	mant, expText, _ := strings.Cut(sci, "e")
	exp, _ := strconv.Atoi(expText)
	if exp < -4 || exp >= 16 {
		return mant + "e" + expText[:1] + fmt.Sprintf("%02d", abs(exp))
	}
	fixed := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(fixed, ".") {
		fixed += ".0"
	}
	return fixed
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Quote は文字列を引用符で囲んで示す。引用符は ' を使い、中に ' があって " が無ければ " を使う。
func Quote(s string) string {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.WriteRune(quote)
	for _, r := range s {
		switch {
		case r == quote || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < ' ' || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x7f:
			b.WriteRune(r)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteRune(quote)
	return b.String()
}

// bytes はバイト列を b'..' の形で示す。
func bytes(data []byte) string {
	quote := byte('\'')
	if strings.IndexByte(string(data), '\'') >= 0 && strings.IndexByte(string(data), '"') < 0 {
		quote = '"'
	}
	var b strings.Builder
	b.WriteByte('b')
	b.WriteByte(quote)
	for _, c := range data {
		switch {
		case c == quote || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\t':
			b.WriteString(`\t`)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\r':
			b.WriteString(`\r`)
		case c < ' ' || c >= 0x7f:
			fmt.Fprintf(&b, `\x%02x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte(quote)
	return b.String()
}
