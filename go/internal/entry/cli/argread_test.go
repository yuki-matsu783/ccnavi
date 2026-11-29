package cli

import (
	"fmt"
	"strings"
	"testing"
)

func testReader() *argReader {
	p := newArgReader()
	p.add(argValue, nil, "--name")
	p.add(argSwitch, false, "-y", "--yes")
	p.add(argList, nil, "--tag")
	p.add(argInt, nil, "--count")
	p.add(argOptional, nil, "--preview")
	p.add(argPair, nil, "--pair")
	return p
}

// 綴りそのものと `--x=値` だけを受け、前方一致・短いオプションの連結は受けない。
func TestArgReaderParse(t *testing.T) {
	cases := []struct {
		args []string
		dest string
		want string // fmt.Sprint の結果。err のときは誤りの文の一部
		err  bool
	}{
		{[]string{"--name", "a"}, "name", "a", false},
		{[]string{"--name=a=b"}, "name", "a=b", false},
		{[]string{"--name="}, "name", "", false},
		{[]string{"--name", "-1"}, "name", "-1", false},
		{[]string{"--name"}, "", "expected one argument", true},
		{[]string{"--name", "--yes"}, "", "expected one argument", true},
		{[]string{"--nam", "a"}, "", "unrecognized arguments: --nam", true},
		{[]string{"-yy"}, "", "unrecognized arguments: -yy", true},
		{[]string{"--yes=1"}, "", "ignored explicit argument", true},
		{[]string{"-y"}, "yes", "true", false},
		{[]string{"--tag", "a", "--tag", "b"}, "tag", "[a b]", false},
		{[]string{"--count", "x"}, "", "invalid int value", true},
		{[]string{"--count=3"}, "count", "3", false},
		{[]string{"--preview"}, "preview", fmt.Sprint(bareYes), false},
		{[]string{"--preview", "v"}, "preview", "v", false},
		{[]string{"--preview", "--yes"}, "preview", fmt.Sprint(bareYes), false},
		{[]string{"--pair", "a", "b"}, "pair", "[a b]", false},
		{[]string{"--pair", "a"}, "", "expected 2 arguments", true},
		{[]string{"x", "--", "--yes", "y"}, "command", "[x --yes y]", false},
	}
	for _, c := range cases {
		ns, err := testReader().Parse(c.args)
		if c.err {
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%q: err = %v, want %q", c.args, err, c.want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: err = %v", c.args, err)
			continue
		}
		if got := fmt.Sprint(ns[c.dest]); got != c.want {
			t.Errorf("%q: %s = %q, want %q", c.args, c.dest, got, c.want)
		}
	}
}
