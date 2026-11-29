package textutil

import "testing"

func TestHead(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{{"日本語です", 3, "日本語"}, {"ab", 5, "ab"}, {"", 0, ""}, {"abc", 0, ""}} {
		if got := Head(c.in, c.n); got != c.want {
			t.Errorf("Head(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestIsASCIIDigits(t *testing.T) {
	for in, want := range map[string]bool{"123": true, "": false, "1a": false, "１２": false, "²": false} {
		if got := IsASCIIDigits(in); got != want {
			t.Errorf("IsASCIIDigits(%q) = %v", in, got)
		}
	}
}

func TestIsWord(t *testing.T) {
	for r, want := range map[rune]bool{'a': true, '_': true, '9': true, 'あ': true, '²': true, '-': false, ' ': false, '/': false} {
		if got := IsWord(r); got != want {
			t.Errorf("IsWord(%q) = %v, want %v", r, got, want)
		}
	}
}

func TestGrouped(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", -1234567: "-1,234,567"} {
		if got := Grouped(n); got != want {
			t.Errorf("Grouped(%d) = %q", n, got)
		}
	}
}
