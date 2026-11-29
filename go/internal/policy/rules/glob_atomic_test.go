package rules

import "testing"

// glob の `*` は、間に固定の文字がある所を決め打ち（アトミックグループ）で読む。決め打ちしても、文字列全体に当たるかどうかは変わらない。
func TestGlobStarAtomicSemantics(t *testing.T) {
	for _, c := range []struct {
		glob, subject string
		want          bool
	}{
		{"*git push*", "git push", true},
		{"*git push*", "x git push origin", true},
		{"*git push*", "git  push", false},
		{"*a*b*", "xaxbx", true},
		{"*a*b*", "bxa", false},
		{"*a*b*", "ab", true},
		{"*a*a*", "a", false},
		{"*a*a*", "aa", true},
		{"*ab*ab", "abab", true},
		{"*ab*ab", "ababx", false},
		{"*ab*ab", "xabyab", true},
		{"a*b*c", "abc", true},
		{"a*b*c", "aXbYc", true},
		{"a*b*c", "acb", false},
		{"a*b*c", "aXcYb", false},
		{"*deploy.sh", "x/deploy.sh", true},
		{"*deploy.sh", "x/deploy.sh.bak", false},
		{"*/docs/*", "a/docs/b", true},
		{"*/docs/*", `a\docs\b`, true},
		{"*/docs/*", "a/docsb", false},
		{"src/*", "src/x/y", true},
		{"src/*", "xsrc/y", false},
		{"*.md", "a\nb.md", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"a[bc]d", "acd", true},
		{"a[!bc]d", "acd", false},
		{"a[!bc]d", "aed", true},
		{"*[0-9]*x", "a5y x", true},
		{"*[0-9]*x", "a x", false},
		{"**/a", "x/a", true},
	} {
		built := compileExpr(c.glob, "", "", "t", "")
		if built.re == nil {
			t.Fatalf("%q: 組み立てられない: %+v", c.glob, built)
		}
		if got := built.re.MatchString(c.subject); got != c.want {
			t.Errorf("glob %q を %q に当てる: got %v, want %v", c.glob, c.subject, got, c.want)
		}
	}
}
