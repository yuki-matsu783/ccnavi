package phase

import (
	"strconv"
	"strings"

	"ccnavi/internal/infra/jsonobj"
	"ccnavi/internal/infra/untyped"
	"ccnavi/internal/tickets/approval/marks"
	"ccnavi/internal/tickets/config/phases"
	"ccnavi/internal/tickets/config/risk"
	"ccnavi/internal/tickets/model/place"
	"ccnavi/internal/tickets/model/ticket"
)

// 止めている間の呼び名。依頼のマーカーが境目で、未依頼はエージェントの番、依頼済みはユーザ待ち。
const (
	labelPreparing = "レビュー準備中"
	labelWaiting   = "レビュー待ち"
)

// Phase は 1 つの親の 1 つのフェーズ。親が計画を持てば Item・Type・Owner が入り、持たなければ番号だけで、
// 子の human_review からレビューの要否を決める。
type Phase struct {
	parent  string
	Number  int
	Tickets []*ticket.Ticket
	// States は子の識別子 → 置き場（状態）。
	States map[string]place.State
	Marks  map[marks.Kind]*jsonobj.Object
	// 計画があるときだけ。Item は計画のステップ、Type は定義、Owner は親の承認済みチケット。
	Item  *ticket.PlanItem
	Type  *phases.PhaseType
	owner *ticket.Ticket
	// risks は子の識別子 → クローズするときに数えた実績のリスクの記録。
	risks map[string]*jsonobj.Object
	// coveredReviews は延期を引き受けた前のフェーズが、定義として宣言している「レビューが要るか」。
	coveredReviews []bool
}

func newPhase(parent string, number int) *Phase {
	return &Phase{
		parent: parent, Number: number,
		States: map[string]place.State{},
		Marks:  map[marks.Kind]*jsonobj.Object{},
		risks:  map[string]*jsonobj.Object{},
	}
}

func (p *Phase) has(kind marks.Kind) bool {
	_, ok := p.Marks[kind]
	return ok
}

// Risk はこのフェーズの実績のリスク（子の最大。同点なら子の並びで先のもの）。無ければ nil。
func (p *Phase) Risk() *jsonobj.Object {
	var best *jsonobj.Object
	for _, t := range p.Tickets {
		record, ok := p.risks[t.ID]
		if !ok {
			continue
		}
		if best == nil || points(record) > points(best) {
			best = record
		}
	}
	return best
}

// points は記録の点。読めない値と無い値は 0。
func points(record *jsonobj.Object) int {
	n, _ := untyped.Int(record.Value("points"))
	return n
}

// RiskEscalates は実績のリスクが、宣言に関わらずレビューが要る扱いにするレベルか。
func (p *Phase) RiskEscalates() bool {
	record := p.Risk()
	if record == nil {
		return false
	}
	level := ""
	if v := record.Value("level"); untyped.Present(v) {
		level = untyped.Text(v)
	}
	return risk.Escalates(risk.Level(level))
}

// RiskLine はユーザ向けの 1 行（`リスク: 58 (HIGH) — …`）。無ければ空。
func (p *Phase) RiskLine() string {
	if body := p.RiskBody(); body != "" {
		return "リスク: " + body
	}
	return ""
}

// RiskBody は RiskLine から頭の `リスク: ` を除いたもの。見出しを自分で付ける側が使う。
func (p *Phase) RiskBody() string {
	record := p.Risk()
	if record == nil {
		return ""
	}
	var hits []string
	if list, ok := record.Value("hits").([]any); ok {
		for _, h := range list {
			if hit, ok := h.(*jsonobj.Object); ok {
				detail := ""
				if v := hit.Value("detail"); untyped.Present(v) {
					detail = untyped.Text(v)
				}
				hits = append(hits, detail)
			}
		}
	}
	text := orDefault(record, "points", 0) + " (" + orDefault(record, "level", "") + ")"
	if len(hits) > 0 {
		text += " — " + strings.Join(hits, "、")
	}
	return text
}

// orDefault は record の key の値を文字列にする。key が無ければ fallback を使う。
func orDefault(record *jsonobj.Object, key string, fallback any) string {
	if v, ok := record.Get(key); ok {
		return untyped.Text(v)
	}
	return untyped.Text(fallback)
}

// Planned は親の計画のステップか。
func (p *Phase) Planned() bool { return p.Item != nil }

// Title はユーザ向けの名前。定義が無ければステップの型の名前、計画も無ければ空。
func (p *Phase) Title() string {
	if p.Type != nil {
		return p.Type.Title
	}
	if p.Item != nil {
		return p.Item.Type
	}
	return ""
}

// Label は `1（設計）` の形。名前が無ければ番号だけ。
func (p *Phase) Label() string {
	if title := p.Title(); title != "" {
		return strconv.Itoa(p.Number) + "（" + title + "）"
	}
	return strconv.Itoa(p.Number)
}

// Deferred はレビューを後のフェーズに延期したステップか。
func (p *Phase) Deferred() bool { return p.Item != nil && p.Item.Deferred }

// ReviewAt はこのフェーズのレビューが行われる番号。延期なら引き受ける番号で、引き受け手が無ければ偽。
func (p *Phase) ReviewAt() (int, bool) {
	if p.owner == nil || !p.Planned() {
		return p.Number, true
	}
	return p.owner.ReviewAt(p.Number)
}

// Covers はこのフェーズのレビューが含む、延期した前のフェーズの番号。
func (p *Phase) Covers() []int {
	if p.owner == nil || !p.Planned() {
		return nil
	}
	return p.owner.CoveredBy(p.Number)
}

// Ended は終わったか。作業中・未着手の子が無く、レビュー待ちかクローズした子が 1 枚以上。取り消しだけでは終わらない。
func (p *Phase) Ended() bool {
	if len(p.States) == 0 {
		return false
	}
	closed := false
	for _, s := range p.States {
		switch s {
		case place.Todo, place.Doing, "":
			return false
		case place.Review, place.Done:
			closed = true
		}
	}
	return closed
}

// declaredReview は計画のステップと定義が言う「レビューが要るか」。ステップの指定が定義より優先し、どちらも
// 言わなければ Unsaid。
func (p *Phase) declaredReview() ticket.Need {
	item, typ := ticket.Unsaid, ticket.Unsaid
	if p.Item != nil {
		item = p.Item.Review
	}
	if p.Type != nil {
		typ = ticket.NeedOf(p.Type.Review)
	}
	return ticket.ChosenReview(item, typ)
}

// ReviewRequired は、このフェーズの終わりにユーザのレビューが要るかを返す。
//
// レビューが要るかを言えるのは、計画のステップ・定義・引き受けた延期。1 つでも要ると言えば要る。
// 子の required: true と実績のリスクは、要るの側にだけ上げる。
// 根拠が 1 つも無いとき（計画が無い、定義が読めない）は、子が要らないと明示しない限り要る。
// 要らない側に倒すと、定義が読めないときにレビューが消えてしまう。
// 延期したフェーズは自分では要らず、引き受けたフェーズが要る。
func (p *Phase) ReviewRequired() bool {
	if p.Deferred() {
		return false
	}
	var closed []*ticket.Ticket
	for _, t := range p.Tickets {
		if s := p.States[t.ID]; s == place.Review || s == place.Done {
			closed = append(closed, t)
		}
	}
	needed := p.RiskEscalates()
	for _, t := range closed {
		needed = needed || t.ReviewRequired == ticket.Needed
	}
	declared := p.coveredReviews
	if d := p.declaredReview(); d.Said() {
		declared = append([]bool{d == ticket.Needed}, declared...)
	}
	if len(declared) > 0 {
		for _, d := range declared {
			needed = needed || d
		}
		return needed
	}
	for _, t := range closed {
		needed = needed || t.ReviewRequired != ticket.Unneeded
	}
	return needed
}

// GateClosed はレビューが済むまで止めているか。止める条件はここだけに置き、hook・ボード・局面が読む。
func (p *Phase) GateClosed() bool {
	return p.Ended() && p.ReviewRequired() && !p.has(marks.Reviewed)
}

// ReviewWaiting は依頼を出したあとの待ちか（ボードの「受け入れ」はこれで出し分ける）。
func (p *Phase) ReviewWaiting() bool { return p.GateClosed() && p.has(marks.Requested) }

// ReviewLabel は止めている間の呼び名。未依頼なら動くのはエージェントでレビュー準備中、依頼済みならレビュー待ち。
func (p *Phase) ReviewLabel() string {
	if p.ReviewWaiting() {
		return labelWaiting
	}
	return labelPreparing
}

// ReviewedOrSkipped はレビューが済んでいるか、要らないか。延期は引き受けるフェーズに委ねる。
func (p *Phase) ReviewedOrSkipped() bool {
	return p.Deferred() || !p.ReviewRequired() || p.has(marks.Reviewed)
}

// coveredReview は延期を引き受けた側に渡す「覆っている分のレビューが要るか」。読めなければ要る（延期できるのは
// レビューのある定義だけなので、読めなくなったことを理由にレビューを消さない）。
func coveredReview(p *Phase) bool {
	if p == nil {
		return true
	}
	d := p.declaredReview()
	return !d.Said() || d == ticket.Needed
}
