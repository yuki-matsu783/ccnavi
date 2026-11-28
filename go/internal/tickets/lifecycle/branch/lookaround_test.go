package branch

import (
	"slices"
	"testing"
)

func marksOf(text string) []string {
	var out []string
	for _, r := range PromptRefs(text) {
		out = append(out, r.mark())
	}
	return out
}

// 番号の後ろの境界（先読み）と、語・記号の前の境界（後読み）、後方参照（noiseTag の閉じタグ）。
func TestPromptRefsBoundaries(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"語のあとの番号", "issue 12 を直す", []string{"issue:12"}},
		{"番号の後ろが数字・英字なら読まない", "issue 12abc", nil},
		{"番号の後ろが助詞", "issue 12を直す", []string{"issue:12"}},
		{"番号の後ろが句点", "issue 12。", []string{"issue:12"}},
		{"番号の後ろが行末", "issue 12", []string{"issue:12"}},
		{"番号の後ろが「つ」は読まない", "issue 2つ目", nil},
		{"語の前が英数字なら読まない", "myissue 12", nil},
		{"語の前が _ なら読まない", "my_issue 12", nil},
		{"語の前が空白なら読む", "see issue 12", []string{"issue:12"}},
		{"PR の語", "PR 7 を見て", []string{"mr:7"}},
		{"PR の前が英字", "UPR 7 を見て", nil},
		{"マージリクエスト", "マージリクエスト 8 を", []string{"mr:8"}},
		{"# の前が行頭", "#5 を直す", []string{"issue:5"}},
		{"# の前が空白", "x #5 を直す", []string{"issue:5"}},
		{"# の前が開き括弧", "(#5)", []string{"issue:5"}},
		{"# の前が語なら読まない", "手順#5を", nil},
		{"# の前が助詞なら読む", "それは#5です", []string{"issue:5"}},
		{"! の前が行頭", "!5 を見て", []string{"mr:5"}},
		{"! の前が語なら読まない", "ab!5 を見て", nil},
		{"# の後ろが助詞でない", "#5つ", nil},
		{"# の後ろが ]", "[#5]", []string{"issue:5"}},
		{"# の後ろが ]（番号の後ろの句読点）", "see #5, #6.", []string{"issue:5", "issue:6"}},
		{"CSS の色", "color: #333", nil},
		{"CSS の色（先頭が 0 でない番号でも）", "background: #123456", nil},
		{"URL の issues", "https://github.com/a/b/issues/152#issuecomment-1", []string{"issue:152"}},
		{"URL の番号の後ろが英字", "https://github.com/a/b/issues/152x", nil},
		{"URL の merge_requests", "https://gitlab.com/a/b/-/merge_requests/9", []string{"mr:9"}},
		{"コードの中は読まない", "`#5` と ```\n#6\n```", nil},
		{"貼り付けの枠は閉じタグまで読まない", "<pasted_content>#5</pasted_content> #6", []string{"issue:6"}},
		{"閉じタグの名前が違えば枠が続く", "<pasted_content>#5</system-reminder> #6", nil},
		{"枠が閉じていなければ末尾まで", "<system-reminder>#5 #6", nil},
		{"閉じタグの大文字小文字は問わない", "<Pasted_Content>#5</PASTED_CONTENT> #6", []string{"issue:6"}},
		{"通知の段落は空行まで", "[ccnavi] #5\n\n#6", []string{"issue:6"}},
	} {
		if got := marksOf(c.text); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q は %v のはず（%v）", c.name, c.text, c.want, got)
		}
	}
}
