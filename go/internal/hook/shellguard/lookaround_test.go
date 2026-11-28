package shellguard

import (
	"slices"
	"testing"
)

// degradedSub の `(?=[\s'";&|)]|$)`。名前の直後の語がサブコマンドとして読めるか。
func TestDegradedSubsLookahead(t *testing.T) {
	for _, c := range []struct {
		name, subject string
		want          []string
	}{
		{"空白で終わる", "sh ccnavi-git.sh commit -m x", []string{"commit"}},
		{"行末で終わる", "sh ccnavi-git.sh push", []string{"push"}},
		{"区切りで終わる", "sh ccnavi-git.sh add;ls", []string{"add"}},
		{"引用で終わる", `sh "ccnavi-git.sh" 'status'`, []string{""}},
		{"括弧で終わる", "(sh ccnavi-git.sh reset)", []string{"reset"}},
		{"語の途中に展開", "sh ccnavi-git.sh co$x", []string{""}},
		{"語の途中に glob", "sh ccnavi-git.sh st*", []string{""}},
		{"名前の直後にサブコマンドが無い", "sh ccnavi-git.sh", []string{""}},
		{"大文字は小文字にして返す", "sh ccnavi-git.sh COMMIT x", []string{"commit"}},
		{"名前が 2 回", "sh ccnavi-git.sh add a; sh ccnavi-git.sh $y", []string{"add", ""}},
	} {
		if got := degradedSubs(c.subject); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q は %v のはず（%v）", c.name, c.subject, c.want, got)
		}
	}
}
