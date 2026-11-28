package judge

import "testing"

// entryWord の `(?<![\w/.-])` と `(?![\w-])`。
func TestEntryWordBoundaries(t *testing.T) {
	for _, c := range []struct {
		text string
		hit  bool
	}{
		{"git status", true},
		{"git", true},
		{"git.exe status", true},
		{"ccnavi --agree", true},
		{"sh ccnavi-git.sh push", true},
		{"cd x && git push", true},
		{"(git push)", true},
		{"/usr/bin/git push", false},
		{"legit push", false},
		{"git-lfs", false},
		{"gitx", false},
		{"my.git push", false},
		{"-git", false},
		{"a_git", false},
		{"/home/u/ccnavi/x", false},
		{"GIT status", true},
	} {
		if got := entryWord.MatchString(c.text); got != c.hit {
			t.Errorf("%q は %v のはず", c.text, c.hit)
		}
	}
}
