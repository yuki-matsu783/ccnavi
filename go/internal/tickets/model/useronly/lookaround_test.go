package useronly

import (
	"testing"

	"ccnavi/internal/infra/shell"
)

// 先読み・後読みを使う式ごとに、止めるべき入力と通すべき入力を 1 組ずつ以上持つ。
// 正規表現の方言に依らない約束（止める範囲）を守るための表で、式の書き方を変えても通ること。

func ruleHits(t *testing.T, subject string) bool {
	t.Helper()
	rule, err := TicketApprovalRule("", "/w")
	if err != nil {
		t.Fatal(err)
	}
	return rule.Compiled.MatchString(subject)
}

type hitCase struct {
	name, subject string
	hit           bool
}

// TicketApprovalRule: pyEnd（入口の名前の後ろの区切り）と notPreview（`--preview` の免除）。
func TestTicketApprovalRuleLookarounds(t *testing.T) {
	quoted := "ccnavi --agree --reason x" + shell.WordSep + "--preview"
	for _, c := range []hitCase{
		{"直に呼ぶ --agree", "ccnavi --agree", true},
		{"--preview が隣なら免除", "ccnavi --agree --preview", false},
		{"--preview が前なら免除しない（後ろだけ見る）", "ccnavi --preview --agree", true},
		{"引用がつないだ --preview は免除しない", quoted, true},
		{"--preview=x は免除しない", "ccnavi --agree --preview=x", true},
		{"--previews は免除しない", "ccnavi --agree --previews", true},
		{"別のコマンドの --preview では免除しない", "ccnavi --agree\x00echo --preview", true},
		{"--yes は --preview があっても止める", "ccnavi --yes --preview", true},
		{"python -m の入口", "python -m ccnavi --agree", true},
		{"python -m の入口の名前の続き", "python -mccnavix --agree", false},
		{"main.py の入口", "python main.py --agree", true},
		{"main.pyc は入口でない", "python main.pyc --agree", false},
		{"入口が行末", "python -m ccnavi", false},
		{"ユーザ専用の sh", "sh ccnavi-user-agree.sh", true},
		{"ユーザ専用の sh の名前の続き", "sh xccnavi-user-agree.sh", true},
	} {
		if got := ruleHits(t, c.subject); got != c.hit {
			t.Errorf("%s: %q は %v のはず（%v）", c.name, c.subject, c.hit, got)
		}
	}
}

func TestUserEntryExcludingPrune(t *testing.T) {
	for _, c := range []hitCase{
		{"user agree", "ccnavi user agree", true},
		{"user prune は別の deny が止める", "ccnavi user prune", false},
		{"user pruned は別物", "ccnavi user pruned", true},
		{"user だけ", "ccnavi user", true},
		{"wrapper の後の user", "ccnavi --root x user agree", true},
		{"-- を挟んだ user", "ccnavi -- user agree", true},
		{"user.email は入口でない", "ccnavi config user.email", false},
	} {
		if got := ruleHits(t, c.subject); got != c.hit {
			t.Errorf("%s: %q は %v のはず（%v）", c.name, c.subject, c.hit, got)
		}
	}
}

// Forbidden: 名前の後ろの区切り（先読み）と、許す副命令の後ろ（否定先読み）。
func TestForbiddenLookarounds(t *testing.T) {
	for _, c := range []hitCase{
		{"全部止める sh", "sh .ccnavi/scripts/ccnavi-sync.sh", true},
		{"名前の続きは別物", "sh .ccnavi/scripts/ccnavi-sync.shx", false},
		{"拡張子の続き", "sh .ccnavi/scripts/ccnavi-sync.sh.bak", false},
		{"区切りの前", "sh .ccnavi/scripts/ccnavi-sync.sh;echo", true},
		{"引用で閉じた名前", `sh ".ccnavi/scripts/ccnavi-sync.sh" a`, true},
		{"許す副命令", "sh .ccnavi/scripts/ccnavi-ticket.sh status", false},
		{"許す副命令の続きは別物", "sh .ccnavi/scripts/ccnavi-ticket.sh statusx", true},
		{"許す副命令に - が続く", "sh .ccnavi/scripts/ccnavi-ticket.sh status-x", true},
		{"許さない副命令", "sh .ccnavi/scripts/ccnavi-ticket.sh approve", true},
		{"副命令なし", "sh .ccnavi/scripts/ccnavi-ticket.sh", true},
		{"review の下見", "sh .ccnavi/scripts/ccnavi-review.sh decide 12 --preview", false},
		{"review の decide", "sh .ccnavi/scripts/ccnavi-review.sh decide 12", true},
		{"git ラッパーの push", "sh .ccnavi/scripts/ccnavi-git.sh push", true},
		{"git ラッパーの push の続き", "sh .ccnavi/scripts/ccnavi-git.sh pushx", false},
		{"git ラッパーの push- の続き", "sh .ccnavi/scripts/ccnavi-git.sh push-x", false},
		{"git ラッパーの status", "sh .ccnavi/scripts/ccnavi-git.sh status", false},
		{"起動の sh の資料", "sh .ccnavi/scripts/ccnavi-launcher.sh --docs", false},
		{"起動の sh の他", "sh .ccnavi/scripts/ccnavi-launcher.sh ticket approve", true},
	} {
		if got := Forbidden(c.subject, ""); got != c.hit {
			t.Errorf("%s: %q は %v のはず（%v）", c.name, c.subject, c.hit, got)
		}
	}
}

// HumanPathForm: guardRead・guardMention・guardExpandedName・expandedOption・userAlone・guardFlag・userScript・wordPattern。
func TestHumanPathFormLookarounds(t *testing.T) {
	for _, c := range []struct {
		name, subject string
		kind          HumanKind
	}{
		{"変数を読むだけ", `echo $CCNAVI_GUARD_TICKET_APPROVAL; true`, humanNone},
		{"波括弧で読むだけ", `x=${CCNAVI_GUARD_TICKET_APPROVAL}; true`, humanNone},
		{"代入は止める", `CCNAVI_GUARD_TICKET_APPROVAL=disable ccnavi status`, humanGuardOff},
		{"波括弧の代入は止める", `${CCNAVI_GUARD_TICKET_APPROVAL:=x} ccnavi status`, humanGuardOff},
		{"名前の続きは別物", `export XCCNAVI_GUARD_TICKET_APPROVALX=1`, humanNone},
		{"名前が語で出る", `export CCNAVI_GUARD_TICKET_APPROVAL=1`, humanGuardOff},
		{"名前の途中に展開", `export CCNAVI_GUARD_TICKET_${X}APPROVAL=1`, humanGuardOff},
		{"フラグで切る", `ccnavi --guard-ticket-approval disable`, humanGuardOff},
		{"フラグが enable なら通す", `ccnavi --guard-ticket-approval enable`, humanNone},
		{"フラグが enable の続きは止める", `ccnavi --guard-ticket-approval enabled`, humanGuardOff},
		{"フラグが enable- の続きは止める", `ccnavi --guard-ticket-approval enable-x`, humanGuardOff},
		{"ユーザ専用の sh", `sh ccnavi-user-agree.sh`, humanUserScript},
		{"ユーザ専用の sh の前が語", `sh xccnavi-user-agree.sh`, humanNone},
		{"ユーザ専用の sh の前が -", `sh -ccnavi-user-agree.sh`, humanNone},
		{"展開を含むオプションと user", `ccnavi user --y${X}es`, humanExpanded},
		{"user が語でない", `ccnavi --y${X}es user.email`, humanNone},
		{"user が語の途中", `ccnavi --y${X}es --user`, humanNone},
		{"展開オプションの前が語", `ccnavi user a--y${X}es`, humanNone},
	} {
		if got, _ := HumanPathForm(c.subject); got != c.kind {
			t.Errorf("%s: %q は %q のはず（%q）", c.name, c.subject, c.kind, got)
		}
	}
}

// ボードの経路の語（wordPattern の前後の `[\w-]`）。
func TestHumanPathFormBoardWords(t *testing.T) {
	for _, c := range []struct {
		name, subject string
		kind          HumanKind
	}{
		{"--via と board", "x --via board", humanBoard},
		{"board が別の語の一部", "x --via dashboard", humanNone},
		{"board の後ろに - が続く", "x --via board-x", humanNone},
		{"--via の前が語", "x a--via board", humanNone},
		{"--agree と --yes", "x --agree --yes", humanBoard},
		{"--yes の続き", "x --agree --yesx", humanNone},
		{"--choices と --digest", "x --choices a --digest b", humanBoard},
	} {
		if got, _ := HumanPathForm(c.subject); got != c.kind {
			t.Errorf("%s: %q は %q のはず（%q）", c.name, c.subject, c.kind, got)
		}
	}
}

// PruneForm: pruneName の後ろの空白（先読み）、pruneWord の前後（`\S` の否定）、previewAfter・previewBefore。
func TestPruneFormLookarounds(t *testing.T) {
	for _, c := range []struct {
		name, subject string
		want          bool
	}{
		{"prune を止める", "ccnavi --prune", true},
		{"名前の直後の空白", "ccnavi --prune --x", true},
		{"名前の続きは別物", "ccnaviX --prune", false},
		{"--prune の続きは別物", "ccnavi --pruned", false},
		{"--prune の前が語", "ccnavi x--prune", false},
		{"後ろの --preview で免除", "ccnavi --prune --preview", false},
		{"前の --preview で免除", "ccnavi --preview --prune", false},
		{"--preview の続きは免除しない", "ccnavi --prune --previews", true},
		{"--preview=x は免除しない", "ccnavi --prune --preview=x", true},
		{"区切りの前の --preview は免除", "ccnavi --prune --preview;echo", false},
		{"別コマンドの --preview では免除しない", "ccnavi --prune\necho --preview", true},
		{"git fetch --prune は名前がない", "git fetch --prune", false},
		{"launcher", "sh ccnavi-launcher.sh --prune", true},
		{"引用をまたぐ --preview は免除しない", `ccnavi --prune --pre"view"`, true},
	} {
		if got := PruneForm(c.subject, "") != ""; got != c.want {
			t.Errorf("%s: %q は %v のはず", c.name, c.subject, c.want)
		}
	}
}

func TestUserPruneFormLookarounds(t *testing.T) {
	for _, c := range []struct {
		name, subject string
		want          bool
	}{
		{"user prune", "ccnavi user prune", true},
		{"名前の続きは別物", "ccnaviX user prune", false},
		{"prune の続きは別物", "ccnavi user pruned", false},
		{"wrapper を挟む", "ccnavi --root x user prune", true},
	} {
		if got := UserPruneForm(c.subject, "") != ""; got != c.want {
			t.Errorf("%s: %q は %v のはず", c.name, c.subject, c.want)
		}
	}
}
