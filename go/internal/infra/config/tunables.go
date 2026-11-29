package config

import (
	"errors"
	"math"
	"os"
	"strconv"
	"time"

	"ccnavi/internal/infra/env"
	"ccnavi/internal/infra/ospath"
)

// Tunable は環境変数で秒数を動かせる時間。判定の答えは変えず、待つ長さと数える長さだけを動かす。
type Tunable struct {
	env     string
	Default time.Duration
}

// Value は環境変数の秒数。無い・読めない・0 以下・有限でない値は既定。
func (t Tunable) Value() time.Duration {
	seconds, ok := Finite(os.Getenv(t.env))
	if !ok || seconds <= 0 {
		return t.Default
	}
	if seconds >= float64(math.MaxInt64)/float64(time.Second) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(seconds * float64(time.Second))
}

var (
	// HookDeadline は 1 回の hook の判定に張る期限。
	HookDeadline = Tunable{env.HookDeadlineSeconds, 3 * time.Second}
	// AskContextWait は確認の前に、直前の発言が会話記録へ書かれるのを待つ上限。
	AskContextWait = Tunable{env.AskContextWaitSeconds, 2500 * time.Millisecond}
	// IntegratePending は SessionStart で、終わっていない integrate の記録を確かめる上限。
	IntegratePending = Tunable{env.IntegratePendingSeconds, 2 * time.Second}
	// SubagentRunningMax は実行中のサブエージェントの印を「実行中」と数える上限。
	SubagentRunningMax = Tunable{env.SubagentRunningMaxSeconds, 4 * time.Hour}
	// TurnStale はターンの印を、更新が無いまま古いと数えるまでの長さ。
	TurnStale = Tunable{env.TurnStaleSeconds, 30 * time.Minute}
	// StopReviewTTL は停止レビューの判定計画を待つ時間と、試行の期限。
	StopReviewTTL = Tunable{env.StopReviewTTLSeconds, 10 * time.Minute}
)

// 書かれた数の読み。設定・環境変数の値を前後の空白を外し、ASCII の 10 進だけを読む（"_" 区切りや全角の数字は読めない値）。
// 下限や既定の扱いは読む側ごとに違うので、ここは読めたかまでを決める（Int は下限も受ける）。

// Int は書かれた整数。読めない値と least より小さい値は fallback。
// int に収まらない値は、正なら math.MaxInt、負なら math.MinInt として least と比べる（桁数の大きい値を、設定の値として使い続けないため）。
func Int(written string, fallback, least int) int {
	n, err := strconv.Atoi(ospath.Strip(written))
	if errors.Is(err, strconv.ErrRange) {
		// strconv は範囲外で、符号に合う端の値を返す。
		err = nil
	}
	if err != nil {
		return fallback
	}
	if n < least {
		return fallback
	}
	return n
}

// Finite は書かれた有限の数。読めない値・inf・nan は false。
func Finite(written string) (float64, bool) {
	value, err := strconv.ParseFloat(ospath.Strip(written), 64)
	if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
		return 0, false
	}
	return value, true
}
