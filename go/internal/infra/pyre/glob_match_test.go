package pyre

import (
	"math/rand/v2"
	"strings"
	"testing"

	"ccnavi/internal/infra/golden"
)

// globSamples は、glob の翻訳の当たり方を見本と突き合わせる glob の並び（決めた乱数から作るので毎回同じ）。
func matchSamples() []string {
	r := rand.New(rand.NewPCG(5, 6))
	chars := []rune("*?[]!-^\\/a.bz &~|é")
	globs := []string{"*", "*git push*", "*/.ccnavi/*", "*.pem", "[a/b]", "[]", "[!]", "[z-a]", "[a-c-e]", "[[:alpha:]]", "a[[:x]b", "[a[:b:]c]"}
	for range 1500 {
		var b strings.Builder
		for range r.IntN(10) {
			b.WriteRune(chars[r.IntN(len(chars))])
		}
		globs = append(globs, b.String())
	}
	return globs
}

// globSubjects は glob 1 本に当てる入力。決めた入力と、glob から作った入力と、決めた乱数の入力。
func globSubjects(r *rand.Rand, g string) []string {
	alphabet := []rune("ab-zA.\\/ ^!]é*?[x~|&\n")
	subs := []string{"", "a", "ab", "abc", "a/b", `a\b`, "git push", "x git push y", "/.ccnavi/x", "a.pem", "b.pem", "é", "\n", "a\nb", "[", "]", "[]", "[!]", "-", "^", "!", "~", "|", "&", "a b", "xaxbx", "a.b", "axb", " ", ":", "a:b", "[:"}
	subs = append(subs,
		strings.NewReplacer("*", "", "?", "a").Replace(g),
		strings.NewReplacer("*", "xy", "?", "z", "[", "", "]", "").Replace(g),
		g)
	for range 16 {
		var b strings.Builder
		for range r.IntN(7) {
			b.WriteRune(alphabet[r.IntN(len(alphabet))])
		}
		subs = append(subs, b.String())
	}
	return subs
}

// packBits は真偽の並びを 16 進の文字列にする（見本を小さく持つ）。
func packBits(bits []bool) string {
	var b strings.Builder
	for i := 0; i < len(bits); i += 4 {
		v := 0
		for j := 0; j < 4 && i+j < len(bits); j++ {
			if bits[i+j] {
				v |= 1 << j
			}
		}
		b.WriteByte("0123456789abcdef"[v])
	}
	return b.String()
}

// TestGlobTranslationKeepsMatches は、glob の翻訳（TranslateGlob は "/" を両方の区切りに当てる形、TranslateFnmatch は fnmatch そのもの）が
// 見本と同じ入力に同じ答えを返すこと。見本は Python の re と fnmatch で当てた答えを 16 進で持つ。
func TestGlobTranslationKeepsMatches(t *testing.T) {
	want := golden.Load[map[string][]string](t, "glob-match")
	r := rand.New(rand.NewPCG(7, 8))
	for i, g := range matchSamples() {
		subs := globSubjects(r, g)
		for _, c := range []struct {
			name    string
			pattern string
			want    string
		}{{"TranslateGlob", TranslateGlob(g), want["any"][i]}, {"TranslateFnmatch", TranslateFnmatch(g), want["fnmatch"][i]}} {
			re, err := Compile("^"+c.pattern, 0)
			if err != nil {
				t.Fatalf("%s(%q) = %q: %v", c.name, g, c.pattern, err)
			}
			got := make([]bool, len(subs))
			for j, s := range subs {
				got[j] = re.Search(s)
			}
			if packBits(got) != c.want {
				t.Errorf("%s(%q) の当たり方が見本と違う", c.name, g)
			}
		}
	}
}
