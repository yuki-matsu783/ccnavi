package rulelint

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// RE2（Go の regexp）で読めない regex は、lint が error で、読めない理由と書き直し方を添えて断る。
// 読める式（`\z`・名前つきグループ・`(?i)`）は断らない。
func TestLintRefusesRegexesRE2CannotRead(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		regex, reason string
	}{
		{`git (?=push)`, "先読みは利用できない"},
		{`git (?!push)`, "否定先読みは利用できない"},
		{`(?<=git )push`, "後読みは利用できない"},
		{`(?<!git )push`, "否定後読みは利用できない"},
		{`(a)\1`, "後方参照は利用できない"},
		{`(?>git push)`, "アトミックグループは利用できない"},
		{`git push\Z`, "`\\Z`（文字列の終わりは `\\z`）は利用できない"},
		{`\S*+push`, "RE2"},
		{`(?:ab)++c`, "RE2"},
		{`git (`, "RE2"},
		{`git push\z`, ""},
		{`(?P<cmd>git) push`, ""},
		{`(?i)git\s+push`, ""},
	}
	for _, c := range cases {
		doc, _ := json.Marshal(map[string]any{"version": 1, "deny": []any{
			rule("id", "r", "match", "Bash", "regex", c.regex, "message", "m"),
			rule("id", "fixed", "match", "Bash", "glob", "*git push*", "message", "m"),
		}})
		path := filepath.Join(root, "rules", "re2.yml")
		write(t, path, string(doc))
		refused := ""
		for _, p := range FileProblems(path, root, Options{}) {
			if s := p.String(); strings.Contains(s, ":r: ") && strings.HasPrefix(s, "error") {
				refused = s
			}
		}
		switch {
		case c.reason == "" && refused != "":
			t.Errorf("%q: 読める式を断った: %s", c.regex, refused)
		case c.reason != "" && !strings.Contains(refused, c.reason):
			t.Errorf("%q: 理由 %q が無い: %q", c.regex, c.reason, refused)
		case c.reason == "RE2" && !strings.Contains(refused, "先読み・後読み・後方参照・アトミックグループ・所有的な繰り返し"):
			t.Errorf("%q: 書き直し方の案内が無い: %q", c.regex, refused)
		}
	}
}
