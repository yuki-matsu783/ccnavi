package planedit

import (
	"ccnavi/internal/infra/jsonobj"
	"ccnavi/internal/policy/rules"
	"ccnavi/internal/tickets/model/ticket"
)

// 答えの JSON は拡張（計画編集タブ・承認の画面）との契約。欄の順も契約なので、変えない。

type jsonObject = jsonobj.Object

func obj(kv ...any) *jsonObject { return jsonobj.NewObject(kv...) }

func ints(ns []int) []any {
	out := make([]any, len(ns))
	for i, n := range ns {
		out[i] = n
	}
	return out
}

func strs(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

func problemTexts(ps []rules.Problem) []any {
	out := make([]any, len(ps))
	for i, p := range ps {
		out[i] = p.String()
	}
	return out
}

// needJSON は要否の宣言を JSON の値にする。書かれていなければ null、書かれていれば true か false。
func needJSON(n ticket.Need) any {
	if !n.Said() {
		return nil
	}
	return n == ticket.Needed
}

// optional は値が無いとき nil（JSON の null）にする。
func optional(n int, ok bool) any {
	if !ok {
		return nil
	}
	return n
}
