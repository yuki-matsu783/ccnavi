package tally

import (
	"ccnavi/internal/infra/untyped"
)

// recordedInt は記録の数の欄。空の値は 0 と読み、数に読めない値は偽を返す。
func recordedInt(v any) (int, bool) {
	if !untyped.Present(v) {
		return 0, true
	}
	return untyped.Int(v)
}
