package selfguard

import (
	"testing"

	"ccnavi/internal/infra/pyre"
	"ccnavi/internal/infra/shell"
)

// 所有的な決め打ち（アトミックグループ）を使う式ごとに、止めるべき入力と通すべき入力を 1 組ずつ以上持つ。
// 式の書き方を変えても止める範囲が変わらないための表。入力は shell.Read が読んだ文字列に当てる（生の文字列に
// 当てる形は *Raw の表）。

func hitsOf(t *testing.T, regex string) func(string) bool {
	t.Helper()
	re, err := pyre.Compile(regex, pyre.IgnoreCase)
	if err != nil {
		t.Fatal(err)
	}
	return func(command string) bool { return re.Search(shell.Read(command).Text) }
}

type shellCase struct {
	command string
	want    bool
}

// sedWrite: 最初の `-i` で決め打ちする。
func TestWriteVerbsSedAtomic(t *testing.T) {
	hits := hitsOf(t, WriteVerbs+`(\.ccnavi/x)`)
	for _, c := range []shellCase{
		{"sed -i s/a/b/ .ccnavi/x", true},
		{"sed -n -i s/a/b/ .ccnavi/x", true},
		{"sed -ni s/a/b/ .ccnavi/x", true},
		{"sed --i s/a/b/ .ccnavi/x", true},
		{"sed -i s/a/b/ other", false},
		{"sed s/a/b/ .ccnavi/x", false},
		{"sed -n p .ccnavi/x", false},
		{"sed -i s/a/b/ other; sed s/a/b/ .ccnavi/x", false},
		{"sed -i s/a/b/ other; sed -i s/a/b/ .ccnavi/x", true},
		{"sed -i -i -i s/a/b/ other", false},
		{"cat x | sed -i s/a/b/ .ccnavi/x", true},
	} {
		if got := hits(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}

// HolderRegex の 4 つの枝（before・after・targetAfter・targetBefore）の決め打ち。
func TestHolderRegexAtomic(t *testing.T) {
	hits := hitsOf(t, HolderRegex(Under(`logs`), logsNames, false))
	for _, c := range []shellCase{
		// before: 元が先、行き先が最後の引数
		{"cp /tmp/decisions.jsonl logs/", true},
		{"mv /tmp/state logs", true},
		{"cp /tmp/x /tmp/decisions.jsonl logs/", true},
		{"cp /tmp/decisions.jsonl /tmp/y logs/", true},
		{"cp -r /tmp/state logs/", true},
		{"cp /tmp/notes.txt logs/", false},
		{"cp /tmp/decisions.jsonl.bak logs/", false},
		{"cp /tmp/decisions.jsonl /tmp/out", false},
		{"cp /tmp/decisions.jsonl /tmp/out/logs/x", false},
		{"cp /tmp/x $y logs/", true},
		{"cp /tmp/* logs/", true},
		// after: `--` のあとの元
		{"cp -- /tmp/decisions.jsonl logs/", true},
		{"cp -- /tmp/notes.txt logs/", false},
		{"cp -- -x /tmp/state logs/", true},
		// targetAfter: `-t <dir>` が元より後ろ
		{"cp /tmp/state -t logs", true},
		{"cp /tmp/notes.txt -t logs", false},
		{"cp /tmp/state -t /tmp/out", false},
		// targetBefore: `-t <dir>` が元より前
		{"cp -t logs /tmp/state", true},
		{"cp -t logs /tmp/notes.txt", false},
		{"cp -t /tmp/out /tmp/state", false},
		{"cp --target-directory=logs /tmp/decisions.jsonl", true},
		// 別のコマンドをまたがない
		{"echo state; cp /tmp/x logs/", false},
		{"cp /tmp/notes.txt /tmp/y; cp /tmp/z logs/", false},
		{"cp /tmp/state /tmp/y; cp /tmp/notes.txt logs/", false},
	} {
		if got := hits(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}

// HolderRegex（ルートを指す行き先。元の名前が決まらない語も数える）と namedOnly（`.git` を持ち込む形）。
func TestHolderRegexNamedOnlyAtomic(t *testing.T) {
	loose := hitsOf(t, HolderRegex(`\.`, `\.git`, false))
	named := hitsOf(t, HolderRegex(`\.`, `\.git`, true))
	for _, c := range []struct {
		command      string
		loose, named bool
	}{
		{"cp -r /tmp/.git .", true, true},
		{"cp -r /tmp/src .", false, false},
		{"cp -r /tmp/$x .", true, false},
		{"cp -r /tmp/* .", true, false},
		{"cp -t . /tmp/.git", true, true},
		{"cp -t . /tmp/src", false, false},
		{"cp -T /tmp/.git .", true, true},
		{"cp /tmp/x /tmp/.git /tmp/out", false, false},
		{"cp /tmp/.git /tmp/y .", true, true},
		{"echo .git; cp /tmp/x .", false, false},
	} {
		if got := loose(c.command); got != c.loose {
			t.Errorf("loose %q: got %v, want %v", c.command, got, c.loose)
		}
		if got := named(c.command); got != c.named {
			t.Errorf("named %q: got %v, want %v", c.command, got, c.named)
		}
	}
}

// GitDirShellRegex の sed・find・xargs の決め打ち。
func TestGitDirShellRegexAtomic(t *testing.T) {
	hits := hitsOf(t, GitDirShellRegex())
	for _, c := range []shellCase{
		// gitSedWrite: -i が式より前・後ろ、-i が無い形
		{"sed -i s/a/b/ .git/config", true},
		{"sed s/a/b/ -i .git/config", true},
		{"sed -n -i 1p .git/config", true},
		{"sed s/a/b/ .git/config", false},
		{"sed -n 1p .git/config", false},
		{"sed -i s/a/b/ other", false},
		{"sed -i s/a/b/ .gitignore", false},
		{"sed -i s/a/b/ x .git/config", true},
		{"sed -i s/a/b/ x; sed s/a/b/ .git/config", false},
		// gitFindWrite
		{"find .git -name x -delete", true},
		{"find . -name x -delete", false},
		{"find .git -name x", false},
		{"find .gitignore -delete", false},
		{"find /tmp/.git -delete", true},
		// gitXargsWrite
		// 書き込みと読み取り
		{"echo x > .git/config", true},
		{"cat .git/config", false},
		{"cp /tmp/x .git/config", true},
		{"cp .git/config /tmp/x", false},
		{"rm -f .git/index.lock", true},
		{"dd if=/tmp/x of=.git/index", true},
		{"dd if=.git/index of=/tmp/x", false},
	} {
		if got := hits(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}

// 生の文字列（読み切れなかった Bash・PowerShell）に当てるときの find・xargs（切れ目に生の `|`・`;`・`&`・改行も数える）。
func TestGitDirShellRegexRaw(t *testing.T) {
	re, err := pyre.Compile(GitDirShellRegex(), pyre.IgnoreCase)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []shellCase{
		{`echo ok; find ".git" -delete`, true},
		{"echo ok && find .git -exec rm {} +", true},
		{"echo ok\nfind .git -delete", true},
		{"echo x | find . -delete", false},
		{`echo ".git" | xargs rm`, true},
		{`ls .gitignore | xargs rm`, false},
		{`ls a | xargs rm`, false},
		{"echo .git/config | xargs tee", true},
		{"echo .github | xargs rm", false},
		{"echo .git | xargs cat", false},
		{"echo .git | xargs rm", true},
		{"find .git -exec rm {} +", true},
		{"find .gitignore -exec rm {} +", false},
		{"find . -exec rm {} +", false},
	} {
		if got := re.Search(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}
