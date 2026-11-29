package pathmatch

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"ccnavi/internal/infra/golden"
)

// globSamples は、glob の翻訳の当たり方を見本と突き合わせる glob の並び（決めた乱数から作るので毎回同じ）。
func globSamples() []string {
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
	for i, g := range globSamples() {
		subs := globSubjects(r, g)
		for _, c := range []struct {
			name    string
			pattern string
			want    string
		}{{"TranslateGlob", TranslateGlob(g), want["any"][i]}, {"TranslateFnmatch", TranslateFnmatch(g), want["fnmatch"][i]}} {
			re, err := regexp.Compile("^" + c.pattern)
			if err != nil {
				t.Fatalf("%s(%q) = %q: %v", c.name, g, c.pattern, err)
			}
			got := make([]bool, len(subs))
			for j, s := range subs {
				got[j] = re.MatchString(s)
			}
			if packBits(got) != c.want {
				t.Errorf("%s(%q) の当たり方が見本と違う", c.name, g)
			}
		}
	}
}

// ルールの glob は先頭に ^ を付けて当てる（ルールの読み込みと同じ）。ここでは当たり方の境界（全体に当たる・区切りの両方の表記・
// 改行・文字クラス）を確かめる。
func TestTranslateGlobMatches(t *testing.T) {
	cases := []struct {
		glob, subject string
		want          bool
	}{
		// 文字列全体に当たる。部分一致は自動で足さない。
		{"git push", "git push", true},
		{"git push", "cd /repo && git push", false},
		{"*git push*", "cd /repo && git push", true},
		// 区切りはどちらの表記にも当たる。
		{"*/secrets/*", "/repo/secrets/token.txt", true},
		{"*/secrets/*", `C:\repo\secrets\token.txt`, true},
		{"*/secrets/*", "/repo/docs/readme.md", false},
		// 語の切れ目は入らない（仕様）。
		{"*sed*", "sedate --now", true},
		{"*sed *", "sedate --now", false},
		{"*foo*bar*", "foobar", true},
		{"*rm -rf *", "rm -r /tmp/x", false},
		{"*", "a\nb", true},
		{"a?c", "a\nc", true},
		{"?", "é", true},
		{"a.b", "axb", false},
		// 末尾の改行は `*` が読む（`\z` は文字列の終わりだけ）。
		{"*.md", "a.md\n", false},
		{"*.md\n", "a.md\n", true},
		// 文字クラスは fnmatch と同じ答え。
		{"[!a-c]x", "ax", false},
		{"[!a-c]x", "dx", true},
		{"[]]", "]", true},
		{"[z-a]", "m", false},
		{"[]-a]", "-", false},
		{"[]-a]", "^", true},
		{`[\]`, `\`, true},
		{"[!]", "[!]", true},
		{"[^a]", "^", true},
		{"[^a]", "b", false},
		{"[[:x]", ":", true},
		{"[[:x]", "x", true},
		{"[[:alpha:]]", "a]", true},
		{"[[:alpha:]]", "b]", false},
		{"[[:alpha:]]", ":]", true},
		// クラスの中の "/" も両方の区切りに当たる。
		{"[a/b]", "/", true},
		{"[a/b]", `\`, true},
		{"[a/b]", "b", true},
		{"[a/b]", `\b]`, false},
		{"x[!/]y", "x/y", false},
		{"x[!/]y", `x\y`, false},
		{"x[!/]y", "x-y", true},
		{"[+-/]", `\`, true},
		{"[+-/]", ",", true},
		{"[/-!]", "/", false}, // 空の範囲は何にも当たらない（fnmatch と同じ）
	}
	for _, c := range cases {
		re, err := regexp.Compile("^" + TranslateGlob(c.glob))
		if err != nil {
			t.Fatalf("TranslateGlob(%q) = %q: %v", c.glob, TranslateGlob(c.glob), err)
		}
		if got := re.MatchString(c.subject); got != c.want {
			t.Errorf("glob %q on %q = %v, want %v (%s)", c.glob, c.subject, got, c.want, TranslateGlob(c.glob))
		}
	}
}

// どの glob からも、RE2 が読める式ができる（組めなければ保護が外れる）。
func TestTranslatedGlobsCompile(t *testing.T) {
	for _, g := range globSamples() {
		for _, translate := range []func(string) string{TranslateGlob, TranslateFnmatch} {
			if _, err := regexp.Compile("^" + translate(g)); err != nil {
				t.Errorf("%q: %v", g, err)
			}
		}
	}
}
