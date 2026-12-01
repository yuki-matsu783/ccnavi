package core

import (
	"strings"
	"testing"

	"ccnavi/internal/harness/run"
)

// 日本語の促しの切り替えの書き誤りを `ccnavi --lint` が warn で言うか。
func TestLintWarnsAMistypedJapaneseGuardSwitch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value *string // nil は未設定
		warns bool
	}{
		{"書き誤りの値は言う", ptr("on"), true},
		{"disable は言わない", ptr("disable"), false},
		{"未設定は言わない", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ws := emptyRoot(t)
			writeFile(t, ws, ".claude/.keep", "")
			run.Git(t, ws, "init", "--quiet", "-b", "main")
			o := run.Opts{Dir: ws}
			if c.value == nil {
				o.Unset = []string{"CCNAVI_JAPANESE_GUARD"}
			} else {
				o.Env = map[string]string{"CCNAVI_JAPANESE_GUARD": *c.value}
			}
			r := run.Ccnavi(t, []string{"--root", ws, "--lint"}, o)
			out := r.Stdout + r.Stderr
			if has := strings.Contains(out, "CCNAVI_JAPANESE_GUARD"); has != c.warns {
				t.Errorf("CCNAVI_JAPANESE_GUARD を言った = %v, want %v: %s", has, c.warns, out)
			}
		})
	}
}
