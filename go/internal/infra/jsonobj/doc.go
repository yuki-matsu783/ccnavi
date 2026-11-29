// Package jsonobj は encoding/json の上に、キーの順序を保つ Object を足す。
// 出力は encoding/json と同じ（区切りは "," と ":"、字下げ時は 1 要素 1 行、文字は UTF-8 のまま、HTML 用の逃がしなし）。
// 読みは JSON として正しいものだけを受け、整数は int、それ以外の数は float64 にする。
package jsonobj
