package internal

// internal/ の下の import の向きを守る。層の小さいパッケージは、層の大きいパッケージを読まない。
// 循環は Go のコンパイラが止めるので、ここでは向きだけを見る。
//
// 層は 2 つの表で決める。topTiers は internal/ 直下の並び。subTiers は親（"tickets" や "tickets/config"）の下を
// さらに分けるときの並びで、同じ親の下の兄弟（とその下）は、層が小さい兄弟だけを読める（層が同じ兄弟は互いに
// 読めない）。subTiers に親が無ければ、その中の兄弟どうしの向きは見ない。親がその下を読むのは見ない。
// 新しいパッケージを足すときは、先にこの表を直す。

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "ccnavi/internal/"

var topTiers = map[string]int{
	"infra":   0,
	"records": 1,
	// ホストの応答の読み方。infra と records（伏せ字）だけを読む。チケットのドメインを知らず、tickets・entry が共有する
	"hostreply": 2,
	"policy":    3,
	"tickets":   4,
	"catalog":   5,
	"hook":      6,
	"entry":     7,
	// テストの道具（harness）と、それを使う CLI を通すテスト（clitest。_test.go だけ）。道具は本体より上に置き、本体から読めないようにする。
	"harness": 8,
	"clitest": 9,
}

var subTiers = map[string]map[string]int{
	"infra": {
		// 0: 何も読まない土台（環境変数の名前・値の書式化・パスの扱いと OS の分岐）
		"env":        0,
		"untyped":    0, // YAML・JSON から読んだ型の無い値を、文に埋める形にして書かれているかを見る
		"textutil":   0, // 文字列の小さな道具（正規化・畳み込み・先頭 n 字・つなぎ）
		"ospath":     0,
		"digest":     0, // 16 進の要約と乱数（記録・バックアップの名前）
		"fault":      0, // 読み手に届くエラーの共通の形（識別子・値・What）。文面は境界が引く
		"lookaround": 0, // RE2 に無い先読み・後読みを、当たりの前後の字の判定として足す
		"reply":      0, // sh の段取りへの答え（1 行 1 項目）の組み立て
		"golden":     0, // テストの見本（testdata の JSON）を読む。テストからだけ読む
		// 1: 土台だけを読む
		"pathcase":    1,
		"isotime":     1, // ISO 8601 の日時を読む
		"jsonobj":     1,
		"platformtag": 1,
		"yaml":        1,
		// 2: ファイル・設定・入出力・照合
		"fsio":      2,
		"config":    2,
		"hookio":    2,
		"pathmatch": 2,
		"shell":     2,
		"tree":      2,
		"yamljson":  2, // YAML の値と JSON の値の写し替え（yaml と jsonobj を読む）
		// 3: fsio の上に立つ
		"git": 3,
	},
	"records": {
		// 0: records のほかを読まない（伏せ字・学びの wiki）
		"redact": 0,
		"wiki":   0,
		// 0: セッションごとのターンの状態と、放置したセッションの引き継ぎ
		"turn":    0,
		"handoff": 0,
		// 0: セッションのコンテキストに乗ったファイルの記録
		"reads": 0,
		// 1: 伏せ字を通して書く（判定の記録・診断ログ）
		"audit":   1,
		"diaglog": 1,
		// 1: 伏せ字を通して材料を残す（Stop の AI 判定の計画・試行・操作実績・集計）
		"stopreview": 1,
		// 2: 判定の記録の上に立つ（拒否と失敗の数え）
		"tally": 2,
		// 3: 記録の名前を持ち主のパッケージから読んで消す（後始末）
		"prune": 3,
	},
	"policy": {
		// 1: ルールの型・読み込み・照合と、ルールを当てる文字列
		"rules": 1,
		// 2: ルールの上に立つ（文面ファイル・ルールの文脈ファイル）
		"texts":   2,
		"ctxfile": 2,
		// 3: ルールファイルの検査（文脈ファイルの置き場を見る）
		"rulelint": 3,
		// 3: 自己防衛（守る場所への書き込みを止める組み込みのルールと、守る対象のバックアップと戻し）
		"selfguard": 3,
		// 4: 組み込みのルール（selfguard の守る形を読む）
		"builtin": 4,
		// 5: 適用するルール集合を決める（組み込みに設定を足す）
		"ruleload": 5,
	},
	"tickets": {
		"model":     0,
		"config":    1,
		"flow":      1,
		"approval":  2,
		"phase":     3,
		"learning":  4,
		"proposal":  4,
		"sync":      5,
		"lifecycle": 6,
		"notice":    7,
		"review":    7,
		"core":      8,
		// テストの道具（testkit）。一番上に置き、本体のコードから読めないようにする。
		"testkit": 9,
	},
	// tickets の各パッケージの中。並びはいまの依存のとおり。
	"tickets/approval": {"marks": 0, "wap": 1},
	"tickets/config":   {"layer": 0, "phases": 1, "risk": 1, "sections": 1, "check": 2},
	"tickets/lifecycle": {
		"closing": 0, "plan": 0, "treegate": 0, "worktrees": 0,
		// 0: git が断った理由の 1 文（land と、sh が git refusal で聞く経路が共有する）
		"refusal": 0,
		// 0: ラッパー（ccnavi-git.sh）が打った git の出力の記録と要約
		"gitlog": 0,
		"stop":   1, "consolidate": 1, "retire": 1, "wapmerge": 1, "ops": 1,
		"integrate": 2,
		"branch":    3,
		// 3: ラッパー（ccnavi-git.sh）の判定。統合先の決め方を integrate から読む
		"gitwrap": 3,
		// 4: 直接作業の取り込み（integrate・integrate-done）。取り込み先がチケットに結び付くかを branch から読む
		"land": 4,
		// 3: チケット作業の入口の事前確認。統合先の決め方を integrate から読む
		"preflight": 3,
		// 4: ワークツリーを出す共通の口。ラッパーと同じ検査を gitwrap から読む
		"treeadd": 4,
		// 5: ワークツリーを出す段取り（ccnavi-start.sh の start、ccnavi-worktree.sh の cut、ccnavi-ticket.sh の ticketsh）。treeadd を読む
		"start": 5, "cut": 5, "ticketsh": 5,
	},
	"tickets/model": {
		"ids": 0, "place": 0, "directcand": 0, "handoffnames": 0, "host": 0, "oplog": 0,
		"useronly": 0, "via": 0,
		"ticket": 1, "standing": 1, "guard": 1,
		"archive": 2, "fields": 2, "form": 2,
	},
	"tickets/proposal": {"internal": 0, "candidates": 0, "propose": 0, "templates": 1, "planedit": 1, "agree": 2, "scaffold": 2},
	"tickets/review":   {"request": 0, "closeout": 1, "decide": 1},
	"tickets/sync":     {"handoff": 0, "mirror": 0, "drafts": 1, "stage": 1},
	// 受入シナリオの実行器の部品。型・シナリオの読み込み（core）の上に、準備・期待の評価、外の世界、人間役、報告、回す流れが立つ。
	"harness/scenario": {"host": 0, "core": 1, "prepare": 2, "judge": 2, "world": 3, "actors": 3, "report": 4, "runner": 5},
	// テストの道具。本体のコードは tickets/testkit と同じく、ここを読まない。
	"harness": {
		// 0: 走った機械から締め出した環境・一時置き場・見本の置き場（ほかの道具が読む土台）
		"base": 0,
		// 1: 実行ファイルの組み立て・GitLab の模擬・見本の組み立て
		"exe": 1, "fakegitlab": 1, "samples": 1, "gitlabapi": 1,
		// 2: 実行ファイルを起こす・PATH のスタブ・契約の形
		"run": 2, "hoststub": 2, "contractshape": 2,
		// 手動の GitLab の道具（Docker の操作・probe。契約の録りは契約の形を読むので 3）。実物を立てる側で、自動テストは本物を立てない
		"gitlabdocker": 2, "gitlabprobe": 2,
		// 3: claude の台本スタブ（契約の形を読む。読み手は teststub と clitest だけ）・組み立ての写し・契約の録り・受入シナリオの実行器の部品・sh を通すテストのファイルと作業場所の道具・ホストの fixture（PATH のスタブの置き方は hoststub を使う）
		"fakeclaude": 3, "treecache": 3, "contractrecord": 3, "shkit": 3, "scenario": 3, "hostfixture": 3,
		// 3 のうち統合結果を見るテストの土台（ワークスペースの雛形と見本の設定。clitest/config が使う）
		"configws": 3,
		// 4: 入口（main）・チケット・フェーズ・レビューを CLI で通すテストが共有する木と本文（treecache の上に立つ。clitest/ticket/…）
		"cmd": 4, "ticketkit": 4,
	},
	// 目録。1 つのツリーの索引（docindex）の上に、ツリーを合わせて引く docs が立つ。
	"catalog": {"docindex": 0, "skills": 0, "docs": 1},
	// hook の中。
	"hook": {
		// サブエージェントの種類・子の担当の案内の行・終わり方の記録と、その上に立つ起動の担当の決定
		"agentkind": 0, "childnote": 0, "outcome": 0,
		"launch": 1,
		// 判定に達せないときの通し方・確認の前の発言の検査・ターン分離のゲート・シェルの書き込みの組み込みの検査
		"failsafe": 0, "askcontext": 0, "turngate": 0, "shellguard": 0,
		// PostToolUse の案内（ラッパーの呼び出しの読みを shellguard から借りる）
		"hint": 1,
		// 作業の決まり（CCNAVI.md）・Stop の判定役の見分け・実行後チェック・判定の文と理由コード
		"ccnavimd": 0, "stopjudge": 0, "post": 0, "reasons": 0,
		// Stop の本文が英語主体かの判定
		"langguard": 0,
		// PreToolUse の判定の本体（上の部品を順に当てる）
		"judge": 2,
		// サブエージェントの始まりと終わり（子の案内・終わり方の記録・実行後チェックの定数を読む）
		"subagent": 2,
		// イベント名から上の部品へ振り分ける入口（実行前・実行後・ターンの区切り・セッションの開始）
		"events": 3,
	},
	// entry の中。検査・診断・状態・版・sh への答えの上に、CLI の入口（cli）と Chrome 拡張の入口（chrome）が立つ。
	"entry": {
		"lint": 0, "diagnose": 0, "status": 0, "version": 0, "shask": 0,
		// 0: セッションの頭の projects/ の一覧（ccnavi-dirs.sh）
		"dirs":    0,
		"suggest": 1, "chrome": 1,
		// 1: 手元をリモートに合わせる sh（ccnavi-sync.sh・ccnavi-fetch.sh）への答え。親の状態を shask、検査を lint から読む
		"catchup": 1,
		"cli":     2,
	},
}

// importsOf は internal/ の下の各パッケージ（internal/ からの相対パス）と、それが読む internal/ のパッケージを返す。
func importsOf(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// テストの import は数えない。テストは本体より上の層のパッケージ（testkit など）を読んでよい。
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(filepath.Dir(path))
		for _, spec := range f.Imports {
			p, _ := strconv.Unquote(spec.Path.Value)
			if rest, ok := strings.CutPrefix(p, modulePrefix); ok {
				out[pkg] = append(out[pkg], rest)
			}
		}
		// import が 1 つも無いパッケージも表の検査に載せるため、空の項目を作る。
		if _, ok := out[pkg]; !ok {
			out[pkg] = nil
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// violation は from が to を読んではいけない理由を返す。読んでよければ空。分かれる所（最初に違う名前）の親の表で比べる。
func violation(from, to string) string {
	fs, ts := strings.Split(from, "/"), strings.Split(to, "/")
	if fs[0] != ts[0] {
		if topTiers[ts[0]] >= topTiers[fs[0]] {
			return "上か同じ層の " + ts[0] + " を読んでいる"
		}
		return ""
	}
	// 最上位が同じなら、最初に名前が違う深さ d を探す。
	d := 1
	for d < len(fs) && d < len(ts) && fs[d] == ts[d] {
		d++
	}
	if d == len(fs) || d == len(ts) {
		return "" // 親と子のあいだ
	}
	tiers, ok := subTiers[strings.Join(fs[:d], "/")]
	if !ok {
		return ""
	}
	if tiers[ts[d]] >= tiers[fs[d]] {
		return "兄弟で上か同じ層の " + strings.Join(ts[:d+1], "/") + " を読んでいる"
	}
	return ""
}

// TestLayers は、全パッケージの import が層の表に沿うこと、表に載らないパッケージが無いことを確かめる。
// 表に無いパッケージを黙って通すと、足した層が検査されないままになる。
func TestLayers(t *testing.T) {
	// テストはこのディレクトリ（go/internal）で走る。ここに infra が無ければ、相対パスの前提が崩れている。
	if _, err := os.Stat("infra"); err != nil {
		t.Fatal(err)
	}
	for pkg, deps := range importsOf(t) {
		// 最上位の層の表に載っているか。
		top := strings.Split(pkg, "/")[0]
		if _, ok := topTiers[top]; !ok {
			t.Errorf("%s: 層の表（topTiers）に無い", pkg)
			continue
		}
		// 兄弟の表（subTiers）を持つ親の下にあるなら、その表にも載っているか。
		parts := strings.Split(pkg, "/")
		for d := 1; d < len(parts); d++ {
			parent := strings.Join(parts[:d], "/")
			if tiers, ok := subTiers[parent]; ok {
				if _, ok := tiers[parts[d]]; !ok {
					t.Errorf("%s: 層の表（subTiers[%s]）に無い", pkg, parent)
				}
			}
		}
		// 読んでいる先が、同じ層か上でないか。
		for _, dep := range deps {
			if why := violation(pkg, dep); why != "" {
				t.Errorf("%s → %s: %s", pkg, dep, why)
			}
		}
	}
}

func TestViolation(t *testing.T) {
	cases := []struct {
		from, to string
		bad      bool
	}{
		{"hook", "infra/git", false},
		{"infra/git", "hook", true},
		{"policy", "records", false},
		{"records", "policy", true},
		{"tickets/core", "tickets/model", false},
		{"tickets/model", "tickets/core", true},
		{"tickets/notice", "tickets/review", true},
		{"infra/git", "infra/fsio", false},
		{"infra/fsio", "infra/git", true},
		{"infra/pathcase", "infra/ospath", false},
		{"infra/ospath", "infra/pathcase", true},
		{"infra/tree", "infra/fsio", true},
		{"tickets/config/check", "tickets/config/risk", false},
		{"tickets/config/risk", "tickets/config/phases", true},
		{"tickets/review/closeout", "tickets/review/request", false},
		{"tickets/review/request", "tickets/review/decide", true},
		{"tickets/lifecycle/integrate/x", "tickets/lifecycle/stop", false},
		{"tickets/approval", "tickets/approval/marks", false},
		{"tickets/lifecycle/stop", "tickets/model", false},
		{"tickets/core", "tickets/testkit", true},
	}
	for _, c := range cases {
		if got := violation(c.from, c.to) != ""; got != c.bad {
			t.Errorf("violation(%q, %q) bad=%v, want %v", c.from, c.to, got, c.bad)
		}
	}
}
