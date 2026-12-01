package events

import (
	"strings"
	"testing"

	"ccnavi/internal/infra/config"
	"ccnavi/internal/infra/hookio"
	"ccnavi/internal/records/audit"
	"ccnavi/internal/tickets/testkit"
)

const englishReply = "The build failed because the configuration file could not be parsed correctly."

func runEnglish(t *testing.T, conf *config.Settings, root string, in hookio.Input) (string, *audit.Record) {
	t.Helper()
	record := &audit.Record{}
	return englishNudge(conf, root, in, record), record
}

// 英語主体の最終回答には、挙げた箇所つきで日本語への書き直しを促し、その促しを記録する。
func TestEnglishNudgeTextAndRecord(t *testing.T) {
	root := stopWorkspace(t, nil, nil, nil, nil)
	conf := testkit.Settings(t, root)
	text, record := runEnglish(t, conf, root, hookio.Input{Event: hookio.Stop, LastAssistantMessage: englishReply})
	for _, want := range []string{codeEnglishNudge + ": ", "「" + englishReply[:20], "日本語に書き直して"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q が無い: %q", want, text)
		}
	}
	if record.Code != codeEnglishNudge || record.Decision != audit.Nudge || !record.Enforced {
		t.Errorf("記録: %+v", record)
	}
}

// 日本語の回、stop_hook_active の回（1 ターンに 1 回）、サブエージェントの回、disable のときは止めない。
func TestEnglishNudgeGates(t *testing.T) {
	root := stopWorkspace(t, nil, nil, nil, nil)
	conf := testkit.Settings(t, root)
	off := testkit.Settings(t, root)
	off.JapaneseGuard = string(config.Disable)
	cases := []struct {
		name string
		conf *config.Settings
		in   hookio.Input
	}{
		{"日本語", conf, hookio.Input{LastAssistantMessage: "ビルドが失敗しました。設定ファイルを読めませんでした。"}},
		{"stop_hook_active", conf, hookio.Input{LastAssistantMessage: englishReply, StopHookActive: true}},
		{"サブエージェント", conf, hookio.Input{LastAssistantMessage: englishReply, AgentID: "a1"}},
		{"disable", off, hookio.Input{LastAssistantMessage: englishReply}},
	}
	for _, c := range cases {
		if text, _ := runEnglish(t, c.conf, root, c.in); text != "" {
			t.Errorf("%s: 止めた: %q", c.name, text)
		}
	}
}
