package langguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ccnavi/internal/infra/hookio"
)

func TestIsEnglish(t *testing.T) {
	long := "The build failed because the configuration file could not be parsed correctly."
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"英語", long, true},
		{"日本語", "ビルドが失敗しました。設定ファイルを読めませんでした。原因を調べます。", false},
		{"短い返事", "Done", false},
		{"コードブロックは数えない", "実行結果です。\n```\n" + strings.Repeat("error ", 20) + "\n```", false},
		{"インラインコードと URL は数えない", "`" + long + "` https://example.com/" + strings.Repeat("a", 40), false},
		{"日本語が英字の 1/3 以上", long + strings.Repeat("あ", 40), false},
	}
	for _, c := range cases {
		if got := IsEnglish(c.text, minLatin); got != c.want {
			t.Errorf("%s: IsEnglish = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMidReportOneLinerNeedsLongParagraph(t *testing.T) {
	short := "Let me check the configuration file first."
	if isMidEnglish(short) {
		t.Errorf("1 行の短い前置きは見ない")
	}
	if !isMidEnglish(short + "\n" + short) {
		t.Errorf("複数行の英語は見る")
	}
	if !isMidEnglish(strings.Repeat(short+" ", 8)) {
		t.Errorf("長い 1 行の英語は見る")
	}
}

func transcript(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const (
	userLine = `{"type":"user","message":{"role":"user","content":"直して"}}`
	toolUse  = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{}}]}}`
	toolRes  = `{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}`
)

func text(s string) string {
	return `{"type":"assistant","message":{"content":[{"type":"text","text":` + quote(s) + `}]}}`
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, "\n", `\n`) + `"` }

const english = "The build failed because the configuration file could not be parsed correctly."

func TestHits(t *testing.T) {
	multi := english + "\n" + english
	cases := []struct {
		name string
		in   hookio.Input
		rows []string
		want int
	}{
		{"最終回答が英語（入力）", hookio.Input{LastAssistantMessage: english}, nil, 1},
		{"最終回答が日本語", hookio.Input{LastAssistantMessage: "ビルドが失敗しました。"}, nil, 0},
		{"JSON だけの回答は見ない", hookio.Input{LastAssistantMessage: "```json\n{\"summary\": \"" + english + "\"}\n```"}, nil, 0},
		{"記録の最終回答が英語", hookio.Input{}, []string{userLine, toolUse, toolRes, text(english)}, 1},
		{"途中報告が複数行の英語", hookio.Input{}, []string{userLine, text(multi), toolUse, toolRes, text("直しました。")}, 1},
		{"1 行の前置きは見ない", hookio.Input{}, []string{userLine, text("Let me check the file."), toolUse, toolRes, text("直しました。")}, 0},
		{"前のターンの英語は見ない", hookio.Input{}, []string{text(english), userLine, text("直しました。")}, 0},
		{"入力と記録で同じ箇所は 1 件", hookio.Input{LastAssistantMessage: english}, []string{userLine, text(english)}, 1},
		// JSON の最終回答は見ないが、途中の英語の報告は見る。
		{"JSON の最終回答でも途中の英語は見る", hookio.Input{LastAssistantMessage: `{"ok": true}`},
			[]string{userLine, text(multi), toolUse, toolRes, text(`{"ok": true}`)}, 1},
		{"サブエージェントの英語は見ない", hookio.Input{},
			[]string{userLine, `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":` + quote(english) + `}]}}`}, 0},
		{"パスと識別子の多い日本語は見ない", hookio.Input{LastAssistantMessage: "go/internal/hook/langguard/langguard.go と stop.go を直した。"}, nil, 0},
		{"長音符の多い日本語は見ない", hookio.Input{LastAssistantMessage: "サーバーのユーザー設定をコンピューターに反映するための確認です。configure server"}, nil, 0},
	}
	for _, c := range cases {
		if len(c.rows) > 0 {
			c.in.TranscriptPath = transcript(t, c.rows...)
		}
		if got := Hits(c.in); len(got) != c.want {
			t.Errorf("%s: Hits = %q, want %d 件", c.name, got, c.want)
		}
	}
}

// 引用するのは、英語主体の行。日本語の前置きの行を英語の箇所として挙げない。
func TestHitsQuoteTheEnglishLine(t *testing.T) {
	got := Hits(hookio.Input{LastAssistantMessage: "まず確認します。\n" + english})
	if len(got) != 1 || !strings.HasPrefix(got[0], "The build failed") {
		t.Errorf("Hits = %q", got)
	}
}

func TestQuotedKeepsFiveAndBrackets(t *testing.T) {
	got := Quoted([]string{"a", "b", "c", "d", "e", "f"})
	if got != "「a」「b」「c」「d」「e」" {
		t.Errorf("Quoted = %q", got)
	}
}
