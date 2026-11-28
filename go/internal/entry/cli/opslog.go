package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"ccnavi/internal/infra/config"
	"ccnavi/internal/infra/fsio"
	"ccnavi/internal/infra/pyjson"
	"ccnavi/internal/infra/textutil"
	"ccnavi/internal/infra/untyped"
	"ccnavi/internal/tickets/model/host"
	"ccnavi/internal/tickets/model/oplog"
	"ccnavi/internal/tickets/review/decide"
)

const (
	opsUsage = "ccnavi: ops の使い方: pending / show <操作ID> / get <操作ID> / " +
		"stage-set <操作ID> <段階ID> <pending|sent|unknown> [URL] [アカウント] / " +
		"begin <種類> <親> <フェーズ> <MR> <キー> <段階ID:種類>… / applied <操作ID> <キー> <値> / " +
		"reconcile <操作ID> <段階ID> <URL,…> <yes|no|error> [アカウント] / " +
		"post-text <操作ID> <段階ID> <ファイル> / resume-plan <操作ID> <ファイル> / resume <操作ID> / " +
		"replied <操作ID> <スレッドの id> <結果> [アカウント] / " +
		"mark-sent <種類> <親> <MR> <キー> <段階ID> <URL> / done <操作ID> / retire <親>\n"
	opsMissing  = "ccnavi: 操作記録 %s が無い\n"
	opsOutState = "ccnavi: 書き先は state の置き場の下に限る"
	// keyFromFile はキーの中身をファイルから取る印（本文そのものをキーにして、衝突を避ける）。
	keyFromFile = "@"
)

// opsCommand は `ccnavi ops <副命令>`。操作記録（`logs/state/ops/`）を読み書きする。sh が送信の段階を記録するために
// 呼ぶ。書く副命令（stage-set・done）は、エージェントが偽の送信済みを書けないよう、実行ファイルを直に呼ぶ形を hook が
// 止める。ネットワークにも git にも触れない。
func opsCommand(stdout, stderr io.Writer, conf *config.Settings, words []string) int {
	if conf.State == "" {
		fmt.Fprintln(stderr, "ccnavi: state の置き場が空。操作記録を扱えない")
		return config.ExitError
	}
	// 操作記録の誤り（oplog.Error）は文をそのまま見せる。それ以外の error は想定外の失敗として扱う。
	code, handled, err := opsStep(stdout, stderr, conf.State, words)
	var opErr *oplog.Error
	switch {
	case errors.As(err, &opErr):
		fmt.Fprintf(stderr, "ccnavi: %s\n", opErr)
		return config.ExitError
	case err != nil:
		// 操作記録の経路には、文面ファイルの識別子を運ぶ error が来ない（root は要らない）。
		return finish(stderr, "", 0, err)
	case !handled:
		io.WriteString(stderr, opsUsage)
		return config.ExitError
	}
	return code
}

// opsStep は副命令 1 つ。形が合わなければ handled が偽。
func opsStep(stdout, stderr io.Writer, state string, words []string) (code int, handled bool, err error) {
	verb := ""
	if len(words) > 0 {
		verb = words[0]
	}
	arg := func(i int) string {
		if i < len(words) {
			return words[i]
		}
		return ""
	}
	// 副命令の名前と語の数が合うものだけ処理する。合わなければ handled を偽にして、呼び手が使い方を出す。
	n := len(words)
	switch {
	case verb == "pending" && n == 1:
		for _, r := range oplog.Pending(state) {
			if r.Broken != "" {
				fmt.Fprintf(stdout, "%s broken\n", r.ID)
				continue
			}
			var left []string
			for _, s := range r.Unfinished() {
				left = append(left, s.ID)
			}
			fmt.Fprintf(stdout, "%s %s %s\n", r.ID, r.Kind, strings.Join(left, ","))
		}
		return config.ExitOK, true, nil
	case verb == "show" && n == 2:
		r, err := loadRecord(stderr, state, words[1])
		if r == nil {
			return config.ExitError, true, err
		}
		if err := pyjson.Write(stdout, r.Object(), pyjson.Options{RawUnicode: true}); err != nil {
			return 0, true, err
		}
		return config.ExitOK, true, nil
	case verb == "get" && n == 2:
		// sh が jq を使わずに読む形（1 行 1 項目）。show の JSON はボードと人が読む。
		r, err := loadRecord(stderr, state, words[1])
		if r == nil {
			return config.ExitError, true, err
		}
		for _, line := range r.Lines() {
			fmt.Fprintln(stdout, line)
		}
		return config.ExitOK, true, nil
	case verb == "stage-set" && n >= 4 && n <= 6:
		return config.ExitOK, true, oplog.StageSet(state, words[1], words[2], oplog.State(words[3]), arg(4), arg(5))
	case verb == "applied" && n == 4:
		return config.ExitOK, true, oplog.AppliedSet(state, words[1], words[2], appliedValue(words[3]))
	case verb == "reconcile" && (n == 5 || n == 6):
		r, err := loadRecord(stderr, state, words[1])
		if r == nil {
			return config.ExitError, true, err
		}
		// reconcile <ID> <段階ID> <見つけた投稿のURL（コンマ区切り）> <一覧を全部読めたか yes|no> [<キー>]。
		// yes・no 以外の値は、一覧を読めなかった（ListFailed）扱いにする。
		var found []string
		for _, u := range strings.Split(words[3], ",") {
			if u != "" {
				found = append(found, u)
			}
		}
		listing := map[string]oplog.Listing{"yes": oplog.ListedAll, "no": oplog.ListedPart}[words[4]]
		if words[4] != "yes" && words[4] != "no" {
			listing = oplog.ListFailed
		}
		verdict, why := oplog.Reconcile(r, words[2], found, listing, arg(5), time.Now())
		fmt.Fprintln(stdout, strings.TrimRight(string(verdict)+" "+why, " "))
		return config.ExitOK, true, nil
	case verb == "begin" && n >= 7:
		return opsBegin(stdout, stderr, state, words)
	case verb == "post-text" && n == 4:
		return opsPostText(stderr, state, words)
	case verb == "resume" && n == 2:
		// 止まった判断の続き（ccnavi-user-decide.sh --resume）が見せる要約と、置く呼び出しに渡す選択とダイジェスト。
		r, err := loadRecord(stderr, state, words[1])
		if r == nil {
			return config.ExitError, true, err
		}
		for _, line := range r.ResumeLines() {
			fmt.Fprintln(stdout, line)
		}
		return config.ExitOK, true, nil
	case verb == "replied" && (n == 4 || n == 5):
		return opsReplied(stdout, stderr, state, words[1], words[2], words[3], arg(4))
	case verb == "resume-plan" && n == 3:
		r, err := loadRecord(stderr, state, words[1])
		if r == nil {
			return config.ExitError, true, err
		}
		if !inStateDir(state, words[2]) {
			fmt.Fprintln(stderr, opsOutState)
			return config.ExitError, true, nil
		}
		return okIf(decide.ResumePlan(r, words[2]) == 0), true, nil
	case verb == "mark-sent" && n == 7:
		// mark-sent <種類> <親> <MR> <キー> <段階ID> <URL>: 目印で見つけた投稿を送り済みにする。キーは begin と同じく
		// 「@<ファイル>」で本文から取れる
		key := words[4]
		if path, ok := strings.CutPrefix(key, keyFromFile); ok {
			key, _ = fsio.ReadText(path, fsio.Strict)
		}
		if key == "" {
			fmt.Fprintln(stderr, "ccnavi: キーにする本文を読めない")
			return config.ExitError, true, nil
		}
		_, err := oplog.MarkSent(state, oplog.Kind(words[1]), words[2], words[3], key, words[5], words[6])
		return config.ExitOK, true, err
	case verb == "retire" && n == 2:
		for _, id := range oplog.RetireParent(state, words[1]) {
			fmt.Fprintln(stdout, id)
		}
		return config.ExitOK, true, nil
	case verb == "done" && n == 2:
		finished, err := oplog.CompleteIfDone(state, words[1])
		if err != nil {
			return 0, true, err
		}
		if finished {
			fmt.Fprintln(stdout, "done")
		} else {
			fmt.Fprintln(stdout, "open")
		}
		return config.ExitOK, true, nil
	}
	return 0, false, nil
}

// opsReplied は `replied <操作ID> <スレッドの id> <取り直した結果> [<アカウント>]`。このスレッドへの返信を送り済みか
// （打ち直し・--resume で二重に返信しない）を `replied yes|no` で答える。記録に送れた印があれば yes、試した印も
// 無ければ no。試した印だけなら、ホストのスレッドの最後のコメントが自分の返信か（host.RepliedByHost）で決め、
// 自分の返信なら送れた印を書く。アカウントが要るのに渡されていなければ `replied account`（sh がホストに聞いて
// 打ち直す。印が無いときにホストへ問い合わせないため）。
func opsReplied(stdout, stderr io.Writer, state, id, thread, result, who string) (int, bool, error) {
	r, err := loadRecord(stderr, state, id)
	if r == nil {
		return config.ExitError, true, err
	}
	applied := func(key string) bool {
		if r.Applied == nil {
			return false
		}
		b, _ := r.Applied.Value(key).(bool)
		return b
	}
	answer := "no"
	switch {
	case applied("reply_" + thread):
		answer = "yes"
	case !applied("reply_try_" + thread):
	case who == "":
		answer = "account"
	case host.RepliedByHost(host.LoadResult(result), thread, who):
		// 印を書けなくても送り済みと答える（書けないまま送り直すと二重に返信する）。
		_ = oplog.AppliedSet(state, id, "reply_"+thread, true)
		answer = "yes"
	}
	fmt.Fprintln(stdout, "replied "+answer)
	return config.ExitOK, true, nil
}

// loadRecord は操作記録を読む。無ければ言って nil。
func loadRecord(stderr io.Writer, state, id string) (*oplog.Record, error) {
	r, err := oplog.Load(state, id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		fmt.Fprintf(stderr, opsMissing, id)
	}
	return r, nil
}

// opsBegin は `begin <種類> <親> <フェーズ> <MR> <キー> <段階ID:種類>…`。キーから決めた ID で記録を作り（既にあれば
// 作らない）、ID を出す。エージェントの review-request・comment・ready が、打ち直しで同じ記録に当たるため。
func opsBegin(stdout, stderr io.Writer, state string, words []string) (int, bool, error) {
	// キーは「@<ファイル>」でファイルの本文から取れる。読めない・空のときは、パスで代えずに止める。
	kind, parent, phaseText, mrText, key := words[1], words[2], words[3], words[4], words[5]
	if path, ok := strings.CutPrefix(key, keyFromFile); ok {
		body, _ := fsio.ReadText(path, fsio.Strict)
		if body == "" {
			// 読めない・空のときにパスで代えると、本文が違っても同じ操作になってしまう
			fmt.Fprintf(stderr, "ccnavi: キーにする本文のファイルを読めない（%s）\n", path)
			return config.ExitError, true, nil
		}
		key = body
	}
	// 段階は `<ID>:<種類>`。種類を省くとコメントの段階とする。
	var stages []oplog.StageSpec
	for _, spec := range words[6:] {
		id, kindText, _ := strings.Cut(spec, ":")
		stage := oplog.StageKind(kindText)
		if stage == "" {
			stage = oplog.StageComment
		}
		stages = append(stages, oplog.StageSpec{ID: id, Kind: stage})
	}
	id, err := oplog.Begin(state, oplog.Kind(kind), oplog.Options{Parent: parent, Phase: digits(phaseText),
		MR: digits(mrText), Stages: stages, ID: oplog.IDFor(kind, parent, phaseText, mrText, key)})
	if err != nil {
		return 0, true, err
	}
	fmt.Fprintln(stdout, id)
	return config.ExitOK, true, nil
}

// digits は数字だけの語の数（数字でない語は 0）。
func digits(text string) int {
	if !textutil.IsASCIIDigits(text) {
		return 0
	}
	n, _ := strconv.Atoi(text)
	return n
}

// opsPostText は `post-text <操作ID> <段階ID> <ファイル>`。段階で投稿する本文を、保存した判断から作り直して書く。
func opsPostText(stderr io.Writer, state string, words []string) (int, bool, error) {
	r, err := loadRecord(stderr, state, words[1])
	if r == nil {
		return config.ExitError, true, err
	}
	// issue と続きのコメントは、置く前に送る（host.WriteOrder）ので、適用が済んでいなくても作れる。決めた内容のコメントは、
	// 起こした続きの子の名前が要るので、置いたあと（適用が済んだあと）に作る。
	needApplied := words[2] == decide.StageNote
	if r.Kind != oplog.KindDecide || (needApplied && (r.Applied == nil || !untyped.Present(r.Applied.Value("local")))) {
		fmt.Fprintln(stderr, "ccnavi: この記録は、まだ適用が済んでいない（投稿の本文は作れない）")
		return config.ExitError, true, nil
	}
	text, ok := decide.PostText(r, words[2])
	if !ok {
		fmt.Fprintf(stderr, "ccnavi: 段階 %s の本文は作れない\n", words[2])
		return config.ExitError, true, nil
	}
	if !inStateDir(state, words[3]) {
		fmt.Fprintln(stderr, opsOutState)
		return config.ExitError, true, nil
	}
	if failed := fsio.WriteText(words[3], text, fsio.LF, fsio.Plain); failed != "" {
		fmt.Fprintf(stderr, "ccnavi: 本文を %s に書けない（%s）\n", words[3], failed)
		return config.ExitError, true, nil
	}
	return config.ExitOK, true, nil
}

// appliedValue は `applied` の値（true・false は真偽、ほかは文字列）。
func appliedValue(text string) any {
	switch text {
	case "true":
		return true
	case "false":
		return false
	}
	return text
}

// inStateDir は出力先が state の置き場の下か。
func inStateDir(state, path string) bool { return inState(&config.Settings{State: state}, path) }
