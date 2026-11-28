package lookaround

import (
	"regexp"
	"slices"
	"testing"
	"unicode"
)

func wordBefore(prev rune, ok bool) bool {
	return !ok || !(unicode.IsLetter(prev) || unicode.IsDigit(prev) || prev == '_')
}

func digitsEnd(rest string) bool { return rest == "" || !unicode.IsDigit([]rune(rest)[0]) }

func TestFindChecksTheCharsAroundAMatch(t *testing.T) {
	p := Pattern{Re: regexp.MustCompile(`#(?P<n>[0-9]+)`), Before: wordBefore, After: digitsEnd}
	for _, c := range []struct {
		text string
		want []string
	}{
		{"#1", []string{"#1"}},
		{"see #12 and #3.", []string{"#12", "#3"}},
		{"a#1", nil},
		{"_#1", nil},
		{"x #1 #2", []string{"#1", "#2"}},
		{"x #1#2", []string{"#1"}},
		{"日本#5", nil},
		{"#1a", []string{"#1"}},
	} {
		var got []string
		for _, loc := range p.Find(c.text) {
			got = append(got, c.text[loc[0]:loc[1]])
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: %v のはず（%v）", c.text, c.want, got)
		}
	}
}

// 条件を満たさない当たりは捨てて、1 字ずらした所から探し直す（後戻りする照合が、次の始まりを試すのと同じ）。
func TestFindRetriesAfterAFailedMatch(t *testing.T) {
	p := Pattern{Re: regexp.MustCompile(`ab+`), Before: func(prev rune, ok bool) bool { return !ok || prev != 'a' }}
	var got []string
	text := "aab xab"
	for _, loc := range p.Find(text) {
		got = append(got, text[loc[0]:loc[1]])
	}
	// `aab` の 2 字目からの `ab` は前が `a` なので外れ、`xab` の `ab` は前が `x` なので当たる。
	if !slices.Equal(got, []string{"ab"}) || len(p.Find(text)) != 1 {
		t.Errorf("%v", got)
	}
}

func TestReplaceAndGroup(t *testing.T) {
	p := Pattern{Re: regexp.MustCompile(`id=(?P<id>[a-z]+)`), Before: wordBefore}
	text := "id=a xid=b id=c"
	out := p.Replace(text, func(loc []int) string { return "<" + p.Group(text, loc, "id") + ">" })
	if out != "<a> xid=b <c>" {
		t.Errorf("%q", out)
	}
	if p.Group(text, p.Find(text)[0], "none") != "" {
		t.Error("無いグループは空")
	}
}

func TestAnchored(t *testing.T) {
	p := Pattern{Re: regexp.MustCompile(`^#[0-9]+`), After: digitsEnd}
	if p.Anchored("#12 x") == nil || p.Anchored("x #12") != nil {
		t.Error("先頭の当たりだけ")
	}
}
