package isotime

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in        string
		want      time.Time
		zoned, ok bool
	}{
		{"2026-01-02T03:04:05+09:00", time.Date(2026, 1, 1, 18, 4, 5, 0, time.UTC), true, true},
		{"20260102", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), false, true},
		{"2026-01-02 03:04:05.5Z", time.Date(2026, 1, 2, 3, 4, 5, 500_000_000, time.UTC), true, true},
		{"2026-02-30", time.Time{}, false, false},
		{"２０２６-01-02", time.Time{}, false, false}, // ASCII の外の数字は読まない
	}
	for _, c := range cases {
		got, zoned, ok := Parse(c.in)
		if ok != c.ok || zoned != c.zoned || !got.Equal(c.want) {
			t.Errorf("Parse(%q) = %v, %v, %v", c.in, got, zoned, ok)
		}
	}
}
