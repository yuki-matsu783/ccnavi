package ids

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ccnavi/internal/infra/config"
	"ccnavi/internal/infra/golden"
	"ccnavi/internal/tickets/testkit"
)

// sh・TS が同じ表（tests/fixtures/branch-to-id.json）で変換と採用の可否の一致を確かめる。
func TestBranchToIDTable(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(testkit.RepoRoot(t), "tests", "fixtures", "branch-to-id.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Convert []struct{ Branch, ID string }
		Adopt   []struct {
			Branch string
			OK     bool
		}
	}
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	for _, c := range table.Convert {
		if got := BranchToID(c.Branch); got != c.ID {
			t.Errorf("BranchToID(%q) = %q, want %q", c.Branch, got, c.ID)
		}
	}
	for _, c := range table.Adopt {
		if problem := AdoptionIDProblem(c.Branch); (problem == "") != c.OK {
			t.Errorf("AdoptionIDProblem(%q) = %q", c.Branch, problem)
		}
	}
}

// 予約した名前は infra/config の先頭の語にも使えない（config はこのリストのコピーを置いている）。
func TestReservedNamesAreNotBranchPrefixes(t *testing.T) {
	for _, name := range config.ReservedBranchIDs() {
		if config.IsBranchPrefix(name) {
			t.Errorf("%s が先頭の語に使える", name)
		}
	}
}

func TestParseChild(t *testing.T) {
	cases := []struct {
		id   string
		want Child
		ok   bool
	}{
		{"web-12-05-01", Child{"web-12", 5, 1}, true},
		{"i0050-02-01", Child{"i0050", 2, 1}, true},
		{"i0050-2-01", Child{}, false},
		{"i0050-02-01\n", Child{}, false},
		{"-02-01", Child{}, false},
	}
	for _, c := range cases {
		got, ok := ParseChild(c.id)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseChild(%q) = %v %v", c.id, got, ok)
		}
	}
	if ChildID("p", 5, 1) != "p-05-01" {
		t.Error(ChildID("p", 5, 1))
	}
}

type idsAnswers struct {
	ID      []string   `json:"id"`
	Branch  []string   `json:"branch"`
	Answer  [][]string `json:"answer"`
	Tail    []bool     `json:"tail"`
	Number  []int      `json:"number"`
	Warning []string   `json:"warning"`
	Serial  []int      `json:"serial"`
	Issue   [][]any    `json:"issue"`
}

var idsNames = []string{
	"feature-12-login", "x", "feature/12-login", "Feature-3-x", "a-01", "feature-7-x-01-02", "feature-9-x-01",
	"", "ガ", "あ-1", "１", ".hidden", "a..b", "a//b", "/a", "a/", "a.", "x/.y", "x/y.lock", "refs/x", "Origin/x",
	"x/HEAD", "x/fetch_head", "main", "MAIN/x", "release-1", "Release/2", "develop", "a b", "a;b",
	strings.Repeat("a", 59), strings.Repeat("a", 65), strings.Repeat("b/", 101) + "c",
	"docs-5-日本語",
}

var idsIssues = [][]any{
	{12, "Login page", "", "feature"},
	{12, "ログイン画面を直す", "web", "fix"},
	{12, "!!!", "", "feature"},
	{12, "Ａｂｃ　ﾃｽﾄ", "", "feature"},
	{12, "release 1 01", "", "feature"},
	{12, "alpha beta gamma delta epsilon zeta eta theta iota kappa", "", "feature"},
	{12, strings.Repeat("長", 60), "", "feature"},
	{0, "x", "", "feature"},
	{3, "x", "bad name", "feature"},
	{3, "x", "", "main"},
	{3, "x", "", "Bad"},
}

func TestIDsMatchGolden(t *testing.T) {
	want := golden.Load[idsAnswers](t, "ids")
	p := config.DefaultBranchPrefixes()
	got := idsAnswers{}
	for _, x := range idsNames {
		got.ID = append(got.ID, IDProblem(x))
		got.Branch = append(got.Branch, BranchProblem(x))
		got.Answer = append(got.Answer, IDAnswer(x))
		got.Tail = append(got.Tail, HasChildTail(x))
		n, _ := IdentifierNumber(x, p)
		got.Number = append(got.Number, n)
	}
	for _, x := range idsNames[:3] {
		got.Warning = append(got.Warning, DirectNameWarning(x, p, ""))
	}
	got.Warning = append(got.Warning, DirectNameWarning("x", p, "/ws"))
	got.Serial = []int{NextSerial(idsNames, p, true), NextSerial(idsNames, p, false)}
	for _, a := range idsIssues {
		ident, _, short, err := IssueIdentifier(a[0].(int), a[1].(string), "", a[2].(string), a[3].(string))
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		got.Issue = append(got.Issue, []any{ident, short, msg})
	}
	gotJSON, _ := json.Marshal(got)
	var round idsAnswers
	_ = json.Unmarshal(gotJSON, &round)
	for _, f := range []struct {
		name      string
		got, want any
	}{
		{"id", round.ID, want.ID}, {"branch", round.Branch, want.Branch}, {"answer", round.Answer, want.Answer},
		{"tail", round.Tail, want.Tail}, {"number", round.Number, want.Number}, {"warning", round.Warning, want.Warning},
		{"serial", round.Serial, want.Serial}, {"issue", round.Issue, want.Issue},
	} {
		if !reflect.DeepEqual(f.got, f.want) {
			t.Errorf("%s\n got  %v\n want %v", f.name, f.got, f.want)
		}
	}
}

func TestIsIntegration(t *testing.T) {
	for _, c := range []struct {
		name, integration string
		want              bool
	}{
		{"main", "", true},
		{"Main", "trunk", true},
		{"trunk", "trunk", true},
		{"Trunk", "trunk", true},
		{"feature-1", "trunk", false},
		{"feature-1", "", false},
	} {
		if got := IsIntegration(c.name, c.integration); got != c.want {
			t.Errorf("IsIntegration(%q, %q) = %v, want %v", c.name, c.integration, got, c.want)
		}
	}
}

func TestIssueIdentifierWithSlugKeepsTheWordAndAddsTheProject(t *testing.T) {
	for _, c := range []struct{ project, want, wantSlug string }{
		{"", "feature-5-login-fix", "login-fix"},
		{"web", "feature-5-web-login-fix", "web-login-fix"},
	} {
		got, slug, short, err := IssueIdentifier(5, "無視されるタイトル", "login-fix", c.project, "feature")
		if err != nil || short || got != c.want || slug != c.wantSlug {
			t.Errorf("project=%q: %q %q %v %v", c.project, got, slug, short, err)
		}
	}
}

func TestSameID(t *testing.T) {
	if !SameID("I0001", "i0001") || SameID("i0001", "i0002") {
		t.Error("SameID")
	}
}
