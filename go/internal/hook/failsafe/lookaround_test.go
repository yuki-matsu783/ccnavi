package failsafe

import "testing"

// pathWord の `(?!/dev/|/proc/)`。判定できないときに通す単独のコマンドの形。
func TestSingleExcludesDevAndProc(t *testing.T) {
	for _, c := range []struct {
		command string
		safe    bool
	}{
		{"pwd", true},
		{"ls", true},
		{"ls src", true},
		{"ls /home/u/x", true},
		{"cat /etc/hosts", true},
		{"cat /dev/zero", false},
		{"cat /dev/", false},
		{"ls /dev/null", false},
		{"head /proc/self/environ", false},
		{"wc /proc/1/status", false},
		{"cat /devices/x", true},
		{"cat /procedure", true},
		{"cat -n x", false},
		{"cat a b", false},
		{"cat x > y", false},
		{"cat x;y", false},
		{"cat $HOME", false},
	} {
		if got := single.Search(c.command); got != c.safe {
			t.Errorf("single(%q) は %v のはず", c.command, c.safe)
		}
	}
}
