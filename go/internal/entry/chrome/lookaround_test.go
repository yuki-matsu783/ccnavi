package chrome

import (
	"testing"

	"ccnavi/internal/infra/ospath"
)

// beforeRoot の後読み（パスの前に来てよい字）。畳む形と畳まない形を 1 組ずつ以上持つ。
func TestRelativeBeforeRootBoundaries(t *testing.T) {
	root := ospath.Join(ospath.Sep, "ws")
	sep := ospath.Sep
	tree := root + sep + ".claude" + sep + "worktrees" + sep + "i0001" + sep
	for _, tc := range []struct{ name, in, want string }{
		{"行の頭", tree + "x.md", "i0001:x.md"},
		{"空白のあと", "see " + tree + "x.md", "see i0001:x.md"},
		{"一重引用のあと", "'" + tree + "x.md'", "'i0001:x.md'"},
		{"二重引用のあと", `"` + tree + `x.md"`, `"i0001:x.md"`},
		{"逆引用のあと", "`" + tree + "x.md`", "`i0001:x.md`"},
		{"開き括弧のあと", "(" + tree + "x.md)", "(i0001:x.md)"},
		{"全角の括弧のあと", "（" + tree + "x.md）", "（i0001:x.md）"},
		{"コロンのあと", "path:" + tree + "x.md", "path:i0001:x.md"},
		{"読点のあと", "a、" + tree + "x.md", "a、i0001:x.md"},
		{"= のあと", "p=" + tree + "x.md", "p=i0001:x.md"},
		{"英字のあとは畳まない", "x" + tree + "x.md", "x" + tree + "x.md"},
		{"/ のあとは畳まない", "/a" + tree + "x.md", "/a" + tree + "x.md"},
		{"ルート直下", "see " + root + sep + "a.md", "see a.md"},
		{"ルートの前が英字なら畳まない", "x" + root + sep + "a.md", "x" + root + sep + "a.md"},
	} {
		if got := relative(root, tc.in); got != tc.want {
			t.Errorf("%s: %q は %q のはず（%q）", tc.name, tc.in, tc.want, got)
		}
	}
}
