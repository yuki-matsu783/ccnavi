package hostreply

import (
	"reflect"
	"testing"
)

// 閉じる語の前の境界（後読み）と、指定の後ろの境界（先読み）。
func TestClosingRefsBoundaries(t *testing.T) {
	for _, c := range []struct {
		name, kind, body string
		want             []string
	}{
		{"語の前が行頭", "github", "Closes #1", []string{"g/p#1"}},
		{"語の前が空白", "github", "this closes #1", []string{"g/p#1"}},
		{"語の前が英字なら拾わない", "github", "precloses #1", nil},
		{"語の前が - なら拾わない", "github", "bug-fix #1", nil},
		{"語の前が _ なら拾わない", "github", "x_closes #1", nil},
		{"語の前が改行", "github", "a\nfixes #2", []string{"g/p#2"}},
		{"指定の後ろが英数字なら拾わない", "github", "Closes #1a", nil},
		{"指定の後ろが _ なら拾わない", "github", "Closes #1_", nil},
		{"指定の後ろが句点", "github", "Closes #1.", []string{"g/p#1"}},
		{"owner/repo の指定", "github", "Fixes o/r#3", []string{"o/r#3"}},
		{"URL の指定", "github", "Resolves https://github.com/o/r/issues/4", []string{"o/r#4"}},
		{"URL の番号の後ろが英字", "github", "Resolves https://github.com/o/r/issues/4x", nil},
		{"gitlab の並べ書き", "gitlab", "Closes #1, #2 and #3x", []string{"g/p#1", "g/p#2"}},
		{"コードの中は拾わない", "github", "`closes #1`", nil},
		{"引用の行は拾わない", "github", "> closes #1\nfixes #2", []string{"g/p#2"}},
	} {
		if got := ClosingRefs(c.kind, "g/p", c.body); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q は %v のはず（%v）", c.name, c.body, c.want, got)
		}
	}
}
