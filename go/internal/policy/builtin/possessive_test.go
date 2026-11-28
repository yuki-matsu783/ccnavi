package builtin

import (
	"testing"

	"ccnavi/internal/infra/pyre"
	"ccnavi/internal/infra/shell"
)

// 所有的な繰り返し（`*+`・`++`）とアトミックグループで決め打ちする式（git push・git reset --hard・再帰的な rm）と、
// 認証情報の式ごとに、止めるべき入力と通すべき入力を持つ。式の書き方を変えても止める範囲が変わらないための表。

type builtinCase struct {
	command string
	want    bool
}

func commandHits(t *testing.T, regex string) func(string) bool {
	t.Helper()
	re, err := pyre.Compile(regex, pyre.IgnoreCase)
	if err != nil {
		t.Fatal(err)
	}
	return func(command string) bool {
		subject := shell.Read(command).Text
		if subject == "" {
			subject = command
		}
		return re.Search(subject)
	}
}

func TestGitPushRegexCases(t *testing.T) {
	hits := commandHits(t, gitPushRegex)
	for _, c := range []builtinCase{
		{"git push", true},
		{"git push origin main", true},
		{"git push --force", true},
		{"git -C /tmp/x push", true},
		{"git -c user.name=x push", true},
		{"git --git-dir /tmp/x/.git push", true},
		{"git --work-tree=/tmp/x push", true},
		{"git --no-pager push", true},
		{"git -c a=b -C x push", true},
		{"git.exe push", true},
		{"/usr/bin/git push", true},
		{"git-push", true},
		{"git-push.exe origin", true},
		{"cd x && git push", true},
		{"git  -C  x  push", true},
		{"git status", false},
		{"git commit -m push", false},
		{"git -c push.default=current status", false},
		{"git log --grep push", false},
		{"git -C push status", false},
		{"git pushx", false},
		{"git push-x", false},
		{"legit push", false},
		{"ccnavi-git.sh push", false},
		{"echo git; push", false},
		{"git push.default", false},
		{"gitpush", false},
		{"git-pushy", false},
		{"git -C", false},
		{"push", false},
	} {
		if got := hits(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}

func TestGitResetHardRegexCases(t *testing.T) {
	hits := commandHits(t, gitResetHardRegex)
	for _, c := range []builtinCase{
		{"git reset --hard", true},
		{"git reset --hard HEAD~1", true},
		{"git reset HEAD~1 --hard", true},
		{"git reset --har", true},
		{"git reset --ha", true},
		{"git reset -q --hard", true},
		{"git -C x reset --hard", true},
		{"git-reset --hard", true},
		{"cd x && git reset --hard", true},
		{"git reset --hard; git reset --soft", true},
		{"git reset --soft; git reset --hard", true},
		{"git reset --soft", false},
		{"git reset", false},
		{"git reset HEAD file", false},
		{"git reset --hardx", false},
		{"git reset --h", false},
		{"git reset -- --hard", false},
		{"git reset -- a; git status --hard", false},
		{"git status --hard", false},
		{"git reset --soft; echo --hard", false},
		{"git resetx --hard", false},
		{"legit reset --hard", false},
		{"echo git reset --hard", true},
		{"git commit -m 'reset --hard'", false},
	} {
		if got := hits(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}

func TestRecursiveDeleteRegexCases(t *testing.T) {
	hits := commandHits(t, recursiveDeleteRegex)
	for _, c := range []builtinCase{
		{"rm -rf x", true},
		{"rm -fr x", true},
		{"rm -r -f x", true},
		{"rm -f -r x", true},
		{"rm x -rf", true},
		{"rm x -r y -f", true},
		{"rm -r x -f", true},
		{"rm --recursive --force x", true},
		{"rm --recursive x --force", true},
		{"rm --force --recursive x", true},
		{"rm -rvf x", true},
		{"rm -Rf x", true},
		{"rm.exe -rf x", true},
		{"cd a && rm -rf x", true},
		{"rm a; rm -rf b", true},
		{"rm -- -rf", false},
		{"rm -- x -rf", false},
		{"rm -r x", false},
		{"rm -f x", false},
		{"rm x", false},
		{"rm -rfx", true},
		{"rm --recursive x", false},
		{"rm --force x", false},
		{"rmdir -rf x", false},
		{"echo rm -rf", true},
		{"git rm -rf x", true},
		{"rm -r a; echo -f", false},
		{"rm -r a; rm -f b", false},
		{"rm -- a; rm -rf b", true},
		{"rm -r -- -f", false},
	} {
		if got := hits(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}

func TestCredentialsRegexCases(t *testing.T) {
	hits := commandHits(t, credentialsRegex)
	for _, c := range []builtinCase{
		{".env", true},
		{"cat .env", true},
		{"cat .envrc", true},
		{"cat x/.env.local", true},
		{"cat ~/.aws/credentials", true},
		{"cat id_rsa", true},
		{"cat key.pem", true},
		{"cat key.pem.bak", true},
		{"cat a/secrets/b", true},
		{"cat a/credentials.json", true},
		{"jq '.a,.env.X'", false},
		{"echo process.env", false},
		{"cat .environment", true},
		{"cat id_rsa_old", false},
		{"cat monkey", false},
		{"cat README.md", false},
		{"cat a.pem2", false},
	} {
		if got := hits(c.command); got != c.want {
			t.Errorf("%q: got %v, want %v", c.command, got, c.want)
		}
	}
}
