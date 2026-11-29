package launch

import "testing"

// wordIn の前後の境界（`(?<![識別子の字])`・`(?![A-Za-z0-9_-])`・`(?!\.[A-Za-z0-9_-])`）。
func TestWordInBoundaries(t *testing.T) {
	for _, c := range []struct {
		name, ident, text string
		hit               bool
	}{
		{"語として出る", "C-1", "C-1 と C-2", true},
		{"前が識別子の字", "C-1", "XC-1 と", false},
		{"前が - なら識別子の字", "C-1", "a-C-1", false},
		{"前が . なら識別子の字", "C-1", "a.C-1", false},
		{"後ろが識別子の字", "C-1", "C-10 と", false},
		{"後ろが - なら識別子の字", "C-1", "C-1-x", false},
		{"後ろの . は文の終わり", "C-2", "C-1 と C-2.", true},
		{"後ろの . に識別子の字が続く", "C-2", "C-2.x", false},
		{"大文字小文字は区別しない", "c-1", "C-1 を", true},
		{"文頭", "C-1", "C-1", true},
		{"日本語に接する", "C-1", "担当はC-1です", true},
	} {
		if got := wordIn(c.ident, c.text); got != c.hit {
			t.Errorf("%s: wordIn(%q,%q) は %v のはず", c.name, c.ident, c.text, c.hit)
		}
	}
}
