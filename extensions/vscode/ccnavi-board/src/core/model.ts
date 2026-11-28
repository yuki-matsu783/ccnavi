/**
 * `ccnavi --explain --json`が出す形。実行ファイルと拡張の契約で、拡張はこれ以外を読まない。
 * 形の定義はccnaviのdocs/11_requirements/json-shapes.md「ボードのJSON」。同じ例がtest/fixtures/board.jsonにあり、
 * Goのテスト（go/internal/clitest/ticket/flow/board_test.go）が同じ例で形を確かめる。
 */
import { readPlans, type ApprovePlan } from "./approvemodel.js";

/** 拡張が読める版。実行ファイルが違う版を出したら、解釈せずに版の違いを伝える */
export const BOARD_VERSION = 1;

/**
 * ボードの列。置き場は4つ（`wip/proposals/{todo,review}/`、`.ccnavi/approved/{doing,done}/`）だが、
 * 列は 承認待ち（`todo/`）/ 進行中（`approved/doing/`と`review/`）/ 完了（`approved/done/`）/ 取り消し
 * （`approved/done/`で`cancelled_at`を持つ）の4つ。レビュー待ちは列ではなくカードの属性で分かる。
 * 5つめのアーカイブは置き場ではなく、手元の退避（`logs/archive/`。`ccnavi-review.sh ready`がクローズした
 * 親子のチケットを移した先）にあるもの。表示するだけで、既定では隠す
 */
export type ProposalState = "todo" | "doing" | "done" | "cancelled" | "archived";
/**
 * 承認済みチケットの今。`archived`は手元の退避（`logs/archive/`）にだけあるもの（JSONの`archived`の欄から組む）。`open`は`.ccnavi/approved/doing/`、`review`は`wip/proposals/review/`（承認済みのまま
 * ユーザのレビューを待つ）、`closed`は`.ccnavi/approved/done/`（取り消しも`cancelled_at`を持ってここ）、`none`は
 * 承認待ちの提案だけ
 */
export type CopyStatus = "open" | "review" | "closed" | "none" | "archived";
export type PhaseState = "planned" | "active" | "ended";
export type TreeKind = "main" | "project" | "worktree";

export interface TreeJson {
  readonly name: string;
  readonly root: string;
  readonly project: string;
  readonly kind: TreeKind;
}

export interface ProposalJson {
  /** 提案の置き場。`todo`（承認待ち）か`review`（レビュー待ち）だけ */
  readonly state: "todo" | "review";
  readonly tree: string;
  readonly tree_root: string;
  readonly path: string;
  /**
   * 親の提案が全体計画（`plan:`）を持つか。`feedback:`だけの親と子は偽（計画編集タブは`plan:`の無い親を開けない）。ボードは計画を読まず、これで親の提案のカードの
   * 「計画編集」を出し分ける
   */
  readonly has_plan: boolean;
}

export interface CopyJson {
  readonly status: CopyStatus;
  readonly approved_at?: string;
  /**
   * 承認の時刻をどこから引いたか。`commit`（doing/ に足したコミット）・
   * `uncommitted`（手で置いてまだコミットしていない。approved_atは空）・空（分からない）
   */
  readonly approved_from?: string;
  readonly path?: string;
}

export interface WorktreeJson {
  readonly exists: boolean;
  readonly path: string;
  readonly project?: string;
}

export interface SeenInJson {
  readonly tree: string;
  readonly state: string;
  readonly path: string;
}

/**
 * 子チケットのフロー。親はnull。
 * `locked`は判定がいまそのファイルへの書き込みを`DENY_TICKET_FLOW_LOCKED`で止めているか（着手中・レビュー中）。
 * 拡張はそのまま受け取るだけで、`started_at`などから組み直さない。
 */
export interface FlowJson {
  /** 読む先の絶対パス（正とする側のツリーの版、無ければ子のワークツリーの版。どちらにも無ければ正とする側のツリーのパス） */
  readonly path: string;
  /** ツリーのルートからの相対。承認済みの領域の固定の置き場（既定`.ccnavi/approved/flows/<子>.yml`） */
  readonly rel: string;
  /** ファイルを持つツリーのルート。保存はここからファイルまでの途中にリンクがあれば書かない */
  readonly tree: string;
  readonly exists: boolean;
  /** ファイルか、ツリーのルートからそこまでの途中がシンボリックリンク（実行ファイルの答え） */
  readonly linked: boolean;
  readonly locked: boolean;
  /**
   * 錠の種類（`locked`が真のとき）。`doing`は着手中、`review`はレビュー中（実行ファイルの答え）。
   * 止めていなければnull
   */
  readonly lock_kind: "doing" | "review" | null;
  /** エージェントが書く下書き。置き場はフローと同じツリーの提案の置き場 */
  readonly draft: FlowDraftJson | null;
}

/** 子のフローの下書き。効力は無く、ユーザがフロー編集画面で取り込んだものだけが効く */
export interface FlowDraftJson {
  /** 絶対パス（既定`<ツリー>/wip/proposals/flows/<子>.yml`） */
  readonly path: string;
  /** ツリーのルートからの相対 */
  readonly rel: string;
  readonly exists: boolean;
  /** ファイルか、ツリーのルートからそこまでの途中がシンボリックリンク（実行ファイルの答え） */
  readonly linked: boolean;
  /**
   * 「提案あり」を出すか。下書きが在り、読めないか、いまのフローと位置とグループ化を除いて違う（いまのフローが無ければ在るだけで真）。
   * 実行ファイルの答え
   */
  readonly differs: boolean;
}

/**
 * フェーズをレビュー完了（`review confirm`）にできるかの、実行ファイルの答え。チケットと記録だけで決まる分だけを
 * 含む。git・ホストに聞く条件は含まない。サイドパネルとカードは、これを読んで操作を出し分ける
 */
export interface ReviewConfirmJson {
  readonly ok: boolean;
  /** できないときの種別（`CORE_CONFIRM_*`）。できるときは空 */
  readonly code: string;
  /** できないときの理由（ユーザ向けの文）。できるときは空 */
  readonly reason: string;
}

/** レビュー待ちのフェーズ1つ。完了にできないものも理由を付けて入る */
export interface InboxReviewJson {
  readonly parent: string;
  readonly phase: number;
  readonly review_confirm: ReviewConfirmJson;
}

/** 取り込み待ちのあるツリー1つ。`tree`は`trees[].root` */
export interface InboxHandoffJson {
  readonly tree: string;
  readonly count: number;
}

/**
 * ユーザ待ちの分類（実行ファイルの答え）。1つのチケットは上から最初に当てはまる1種類だけに入る。
 * 拡張は数を並べるだけで、分け直さない
 */
export interface InboxJson {
  /** 承認待ち（`pending_approval`と同じ） */
  readonly approval: readonly string[];
  /** レビュー待ちのフェーズ */
  readonly review: readonly InboxReviewJson[];
  /** `attention`のうち上の2つに入らないチケット */
  readonly notice: readonly string[];
  /** ツリーごとの取り込み待ちの数（0のツリーは無い） */
  readonly handoff: readonly InboxHandoffJson[];
  /** `attention`ではなく、フローの下書きが「提案あり」の子 */
  readonly flow_draft: readonly string[];
}

/**
 * 満たしていない先行1本。承認と着手は、先行が全部`.ccnavi/approved/done/`に在って取り消しでないことを
 * 求める。その答えを実行ファイルが出し、拡張はそのまま受け取るだけ（先行の置き場から組み直さない）。
 */
export interface PredecessorUnmetJson {
  readonly ticket: string;
  /** `todo` / `doing` / `review`（クローズすれば満たす）、`cancelled` / `missing` / `scattered`（待っても満たさない） */
  readonly state: string;
  /** ユーザ向けの言葉（「作業中（doing/）」など）。実行ファイルが付ける */
  readonly label: string;
}

/**
 * 親のワークツリーのリモートとの差（`ccnavi --explain --json`の`remote`）。最後に取ってきたoriginとの差で、
 * ネットワークには出ない。`ahead`（未送信）と`behind`（遅れ）は、リモート追跡のrefが無い・読めないとnull。
 */
export interface RemoteJson {
  readonly branch: string;
  readonly ahead: number | null;
  readonly behind: number | null;
}

export interface TicketJson {
  readonly ticket: string;
  readonly parent: string;
  readonly phase: number | null;
  readonly title: string;
  readonly project: string;
  readonly issue: number | null;
  /** 親だけ。親を載せるMRの番号（親チケットの`mr:`）。無ければnull */
  readonly mr: number | null;
  /** 親だけ。親のブランチ名。子は空 */
  readonly branch: string;
  /** 親だけ。親のワークツリーがあるときのリモートとの差。子・ワークツリーなしはnull */
  readonly remote: RemoteJson | null;
  readonly predecessors: readonly string[];
  /** 満たしていない先行。空なら満たしている（先行が無い・クローズしたチケットも空） */
  readonly predecessors_unmet: readonly PredecessorUnmetJson[];
  /** 子の`human_review`。`required`がnullなら宣言なし（計画のステップとフェーズ定義に従う） */
  readonly human_review: { readonly required: boolean | null; readonly reason: string };
  readonly proposal: ProposalJson | null;
  /** 完了した計画付きの親から、テンプレートの下書きを作れるか */
  readonly template_draft: boolean;
  /**
   * 空でなければ「読めるが信頼できない」理由（親が引けないなど、範囲をどこで切り詰めるか決まらない）。判定はこのチケットの
   * ワークツリーへの書き込みを`DENY_TICKET_BLOCKED`で全部止める。`copy.status`は
   * `open`のままなので、止まっていることはこの欄でしか分からない。
   */
  readonly blocked: string;
  readonly copy: CopyJson;
  readonly worktree: WorktreeJson;
  readonly started_at: string;
  readonly completed_at: string;
  readonly base_sha: string;
  /** finishが親のブランチへ合流した子の先頭。合流していなければ空（表示だけ） */
  readonly merged_sha: string;
  readonly cancelled_at: string;
  readonly cancel_reason: string;
  /**
   * 作業中か（承認済みチケットが`doing/`にあり、着手していて、終わってもいないし取り消されてもいない）。
   * 実行ファイルが決め、拡張は`started_at`などから組み直さない
   */
  readonly in_progress: boolean;
  readonly seen_in: readonly SeenInJson[];
  /** どれが正か決まらないチケットの全部。決まっていれば空 */
  readonly scattered: readonly SeenInJson[];
  readonly risk: Record<string, unknown> | null;
  readonly judge: Record<string, unknown> | null;
  /** 子のフロー。親はnull */
  readonly flow: FlowJson | null;
  /** 読み手が気づくべき不備の文。実行ファイルが組み、ボードはそのまま出す */
  readonly issues: readonly string[];
  /** ユーザが動く必要があるか。実行ファイルが決め、ボードは「ユーザ待ちのみ」でこれを見るだけ */
  readonly attention: boolean;
}

/** いまターンの途中にいるセッション。時刻はUNIX秒 */
export interface TurnJson {
  readonly session: string;
  /** ターンが始まった時刻 */
  readonly since: number;
  /** 最後にツールの呼び出しがあった時刻 */
  readonly seen: number;
}

/**
 * 手元の退避（`logs/archive/`）にあるクローズしたチケット1件。表示のためだけの欄で、実行ファイルは判定に混ぜない。
 * 置き場（`tickets`）に同じ識別子があるものは、実行ファイルがここに出さない
 */
export interface ArchivedTicketJson {
  readonly ticket: string;
  readonly parent: string;
  readonly phase: number | null;
  readonly title: string;
  readonly project: string;
  /** 退避したファイルの絶対パス（`<ワークスペース>/logs/archive/<リポジトリ>/done/<識別子>.md`） */
  readonly path: string;
  readonly started_at: string;
  readonly completed_at: string;
  /** finishが親のブランチへ合流した子の先頭。合流していなければ空か無い（表示だけ） */
  readonly merged_sha?: string;
  readonly cancelled_at: string;
  readonly cancel_reason: string;
}

export interface PhaseJson {
  readonly number: number;
  readonly type: string;
  readonly title: string;
  readonly label: string;
  readonly state: PhaseState;
  readonly tickets: readonly string[];
  readonly states: Readonly<Record<string, string>>;
  readonly marks: Readonly<Record<string, Record<string, unknown>>>;
  readonly review_required: boolean;
  readonly gate_closed: boolean;
  /** 依頼を出したのに止まったまま（ユーザのレビュー待ち）。判定が出した値で、拡張は組み直さない */
  readonly review_waiting: boolean;
  readonly deferred: boolean;
  readonly review_at: number | null;
  readonly covers: readonly number[];
  readonly risk: Record<string, unknown> | null;
  readonly risk_escalates: boolean;
  readonly risk_line: string;
  /** 手でdone/ に動かされた子の確認待ち・移動が未共有など。判定が出す1行。無ければ空 */
  readonly manual: string;
  /** このフェーズをレビュー完了にできるか。判定は実行ファイルが持ち、拡張は組み直さない */
  readonly review_confirm: ReviewConfirmJson;
}

export interface ParentJson {
  readonly ticket: string;
  readonly closed: boolean;
  readonly stage: string;
  readonly plan: readonly unknown[];
  readonly feedback: readonly unknown[] | null;
  /**
   * 計画の流れ（図の中身。計画ごとに1件）。承認のpreviewの`plans`と同じ形で、実行ファイルの同じ関数が組む。
   * 計画を持たない親は空で、チケット管理画面は「計画の流れを見る」を出さない
   */
  readonly plans: readonly ApprovePlan[];
  readonly close_early: Record<string, unknown> | null;
  readonly ready: Record<string, unknown> | null;
  readonly phases: readonly PhaseJson[];
}

/** 設定ファイル1本の場所 */
export interface LayerFileJson {
  /** 実行ファイルが解いたパス。ファイルが無くても本来の場所を指す */
  readonly path: string;
  /** 読めなかった理由。空なら読めた（無いファイルも空として読めた扱い） */
  readonly unreadable: string;
}

/**
 * 設定（layer）1つ（共通・ワークスペース・プロジェクトの設定のどれか）。拡張が使うのはルール・配点・フェーズ定義の
 * ファイルの場所と、読めなかった理由だけなので、それだけを読む。宣言の中身は読まない（統合結果の表示は`sums`から読む）。
 */
export interface LayerJson {
  /** `common` / `self` / プロジェクトの名前 */
  readonly name: string;
  readonly rules: LayerFileJson;
  /** リスクの配点のファイル（`risk`の`path`と`unreadable`） */
  readonly risk: LayerFileJson;
  /**
   * フェーズ定義のファイル（`phases_file`）。読めなければ`unreadable`に理由が入る（そのファイルの定義は空として扱われる）
   */
  readonly phasesFile: LayerFileJson;
}

/** 統合結果に入ったルール1件（`sums[].rules`の`deny` / `ask` / `allow`の要素）。実行ファイルが出した値をそのまま持つ */
export interface SumRuleJson {
  /** 設定の名前を付けたid（共通は裸、ほかは`<設定>:<id>`） */
  readonly id: string;
  readonly section: string;
  /** どの設定から来たか */
  readonly source: string;
  readonly match: string;
  /** 書いた形式（`glob` / `regex`）と、書いたままの式 */
  readonly kind: string;
  readonly written: string;
  /** 翻訳後の正規表現 */
  readonly pattern: string;
  readonly message: string;
}

/** 統合結果に入ったリスクの項目1件 */
export interface SumFactorJson {
  readonly id: string;
  readonly source: string;
  readonly kind: string;
  /** 加点条件の値。数でも文字列でも文字にして持つ */
  readonly value: string;
  readonly points: number | null;
  readonly message: string;
}

/** 統合結果に入ったフェーズ定義1件 */
export interface SumPhaseJson {
  readonly id: string;
  readonly source: string;
  readonly kind: string;
  readonly title: string;
  readonly review: boolean;
  readonly scope: readonly string[];
}

/**
 * 統合結果（`sums[]`）の1件。「共通設定 + その設定」の読み取り用の結果で、実行ファイルが判定と同じ関数で組む。
 * 拡張はこれを足し直さず、そのまま見せる。順は ワークスペース（`self`）→ プロジェクト（名前順）。
 * パスを持たないツール（Bashなど）が適用する、全プロジェクトの設定を足した統合結果ではない。
 */
export interface SumJson {
  /** `self` / プロジェクトの名前 */
  readonly name: string;
  /** 足した設定。`["common", <name>]` */
  readonly layers: readonly string[];
  readonly rules: {
    /** その設定のルールファイルの場所 */
    readonly path: string;
    /** 読めなかった理由。空なら読めた（無いファイルは空として読めた扱い） */
    readonly unreadable: string;
    /** ファイルが無い */
    readonly missing: boolean;
    readonly deny: readonly SumRuleJson[];
    readonly ask: readonly SumRuleJson[];
    readonly allow: readonly SumRuleJson[];
  };
  readonly risk: {
    /** リスクレベルの閾値（実際に使う値） */
    readonly levels: Readonly<Record<"medium" | "high" | "critical", number | null>>;
    readonly factors: readonly SumFactorJson[];
    /** 内容が不正で空に戻したときの理由。空なら無い */
    readonly fallback: string;
    readonly problems: readonly string[];
  };
  /**
   * 共通設定 + その設定のフェーズ定義（判定に使う和）。`path`と`unreadable`はその設定ファイル。
   * 各定義の`source`が出どころ（`common`かその設定の名前）
   */
  readonly phases: {
    readonly path: string;
    readonly unreadable: string;
    readonly types: readonly SumPhaseJson[];
  };
}

export interface BoardJson {
  readonly version: number;
  readonly root: string;
  readonly generated_at: string;
  readonly settings: {
    /**
     * 動作モード。hookがいま使うはずの値を実行ファイルが解決したもの（enable / dry-run / disable）。
     * 読めない値はenableになっている
     */
    readonly mode: string;
    /** チケット制御を使うか。実行ファイルが解決した値（enable / disable） */
    readonly ticket_control: string;
    readonly tickets: string;
    readonly approved: string;
    readonly projects: string;
  };
  readonly trees: readonly TreeJson[];
  /** 順序は 共通設定 → ワークスペースの設定 → プロジェクトの設定（名前順） */
  readonly layers: readonly LayerJson[];
  /** 順序は、ワークスペースの統合結果 → プロジェクトの統合結果（名前順） */
  readonly sums: readonly SumJson[];
  readonly projects: readonly string[];
  readonly problems: readonly string[];
  readonly pending_approval: readonly string[];
  /** ユーザ待ちの分類 */
  readonly inbox: InboxJson;
  readonly tickets: readonly TicketJson[];
  readonly parents: readonly ParentJson[];
  /** 手元の退避にあるクローズしたチケット（表示用） */
  readonly archived: readonly ArchivedTicketJson[];
  /**
   * いまターンの途中にいるセッション。ターン中に設定ファイルを直すと、次のツール呼び出しで
   * 戻されることがある
   */
  readonly turns: readonly TurnJson[];
}

export type ParseResult =
  | { readonly ok: true; readonly board: BoardJson }
  | { readonly ok: false; readonly error: string };

/**
 * 実行ファイルの標準出力を読む。欠けている項目は既定値で埋め、版が違えば読まない。
 * 1件の欠けで全体を破棄しないのは、参考にした拡張の「1枚の不備で他を止めない」に倣う。
 */
export function parseBoardJson(text: string): ParseResult {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch (error) {
    return { ok: false, error: `JSONとして解釈できません: ${(error as Error).message}` };
  }
  if (!isRecord(raw)) {
    return { ok: false, error: "JSONの最上位がオブジェクトではありません" };
  }
  const version = typeof raw.version === "number" ? raw.version : NaN;
  if (version !== BOARD_VERSION) {
    return {
      ok: false,
      error: `ccnavi --explain --jsonの版が違います（拡張は${BOARD_VERSION}、ccnaviは${String(raw.version)}）。拡張かccnaviを更新して、版を揃えてください。`,
    };
  }
  const settings = isRecord(raw.settings) ? raw.settings : {};
  return {
    ok: true,
    board: {
      version,
      root: str(raw.root),
      generated_at: str(raw.generated_at),
      settings: {
        mode: str(settings.mode),
        ticket_control: str(settings.ticket_control),
        tickets: str(settings.tickets),
        approved: str(settings.approved),
        projects: str(settings.projects),
      },
      trees: list(raw.trees).filter(isRecord).map(tree),
      layers: list(raw.layers).filter(isRecord).map(layer),
      sums: list(raw.sums).filter(isRecord).map(sum),
      projects: list(raw.projects).map(str),
      problems: list(raw.problems).map(str),
      pending_approval: list(raw.pending_approval).map(str),
      inbox: inboxOf(isRecord(raw.inbox) ? raw.inbox : {}),
      tickets: list(raw.tickets).filter(isRecord).map(ticket),
      parents: list(raw.parents).filter(isRecord).map(parent),
      archived: list(raw.archived).filter(isRecord).map(archived),
      turns: list(raw.turns).filter(isRecord).map(turnOf),
    },
  };
}

function inboxOf(raw: Record<string, unknown>): InboxJson {
  return {
    approval: list(raw.approval).map(str),
    review: list(raw.review)
      .filter(isRecord)
      .map((r) => ({ parent: str(r.parent), phase: typeof r.phase === "number" ? r.phase : 0, review_confirm: reviewConfirmOf(r.review_confirm) })),
    notice: list(raw.notice).map(str),
    handoff: list(raw.handoff)
      .filter(isRecord)
      .map((h) => ({ tree: str(h.tree), count: typeof h.count === "number" ? h.count : 0 })),
    flow_draft: list(raw.flow_draft).map(str),
  };
}

function reviewConfirmOf(raw: unknown): ReviewConfirmJson {
  const r = isRecord(raw) ? raw : {};
  return { ok: r.ok === true, code: str(r.code), reason: str(r.reason) };
}

function tree(raw: Record<string, unknown>): TreeJson {
  const kind = str(raw.kind);
  return {
    name: str(raw.name),
    root: str(raw.root),
    project: str(raw.project),
    kind: kind === "project" || kind === "worktree" ? kind : "main",
  };
}

function layer(raw: Record<string, unknown>): LayerJson {
  const file = (value: unknown): LayerFileJson => {
    const record = isRecord(value) ? value : {};
    return { path: str(record.path), unreadable: str(record.unreadable) };
  };
  return { name: str(raw.name), rules: file(raw.rules), risk: file(raw.risk), phasesFile: file(raw.phases_file) };
}

function sum(raw: Record<string, unknown>): SumJson {
  const rules = isRecord(raw.rules) ? raw.rules : {};
  const risk = isRecord(raw.risk) ? raw.risk : {};
  const phases = isRecord(raw.phases) ? raw.phases : {};
  const levels = isRecord(risk.levels) ? risk.levels : {};
  const rule = (item: Record<string, unknown>): SumRuleJson => ({
    id: str(item.id),
    section: str(item.section),
    source: str(item.source),
    match: str(item.match),
    kind: str(item.kind),
    written: str(item.written),
    pattern: str(item.pattern),
    message: str(item.message),
  });
  return {
    name: str(raw.name),
    layers: list(raw.layers).map(str),
    rules: {
      path: str(rules.path),
      unreadable: str(rules.unreadable),
      missing: rules.missing === true,
      deny: list(rules.deny).filter(isRecord).map(rule),
      ask: list(rules.ask).filter(isRecord).map(rule),
      allow: list(rules.allow).filter(isRecord).map(rule),
    },
    risk: {
      levels: { medium: num(levels.medium), high: num(levels.high), critical: num(levels.critical) },
      factors: list(risk.factors)
        .filter(isRecord)
        .map((f) => ({ id: str(f.id), source: str(f.source), kind: str(f.kind), value: String(f.value ?? ""), points: num(f.points), message: str(f.message) })),
      fallback: str(risk.fallback),
      problems: list(risk.problems).map(str),
    },
    phases: {
      path: str(phases.path),
      unreadable: str(phases.unreadable),
      types: list(phases.types)
        .filter(isRecord)
        .map((t) => ({ id: str(t.id), source: str(t.source), kind: str(t.kind), title: str(t.title), review: t.review !== false, scope: list(t.scope).map(str) })),
    },
  };
}

function remote(raw: Record<string, unknown>): RemoteJson {
  return {
    branch: str(raw.branch),
    ahead: num(raw.ahead),
    behind: num(raw.behind),
  };
}

function ticket(raw: Record<string, unknown>): TicketJson {
  const review = isRecord(raw.human_review) ? raw.human_review : {};
  const copy = isRecord(raw.copy) ? raw.copy : {};
  const worktree = isRecord(raw.worktree) ? raw.worktree : {};
  const status = str(copy.status);
  return {
    ticket: str(raw.ticket),
    parent: str(raw.parent),
    phase: num(raw.phase),
    title: str(raw.title),
    project: str(raw.project),
    issue: num(raw.issue),
    mr: num(raw.mr),
    branch: str(raw.branch),
    remote: isRecord(raw.remote) ? remote(raw.remote) : null,
    predecessors: list(raw.predecessors).map(str),
    predecessors_unmet: list(raw.predecessors_unmet)
      .filter(isRecord)
      .map((p) => ({ ticket: str(p.ticket), state: str(p.state), label: str(p.label) })),
    human_review: { required: typeof review.required === "boolean" ? review.required : null, reason: str(review.reason) },
    proposal: isRecord(raw.proposal) ? proposal(raw.proposal) : null,
    blocked: str(raw.blocked),
    copy: {
      status: status === "open" || status === "review" || status === "closed" ? status : "none",
      approved_at: str(copy.approved_at),
      approved_from: str(copy.approved_from),
      path: str(copy.path),
    },
    worktree: {
      exists: worktree.exists === true,
      path: str(worktree.path),
      project: str(worktree.project),
    },
    started_at: str(raw.started_at),
    completed_at: str(raw.completed_at),
    base_sha: str(raw.base_sha),
    merged_sha: str(raw.merged_sha),
    cancelled_at: str(raw.cancelled_at),
    cancel_reason: str(raw.cancel_reason),
    in_progress: raw.in_progress === true,
    seen_in: seenIn(raw.seen_in),
    scattered: seenIn(raw.scattered),
    risk: isRecord(raw.risk) ? raw.risk : null,
    judge: isRecord(raw.judge) ? raw.judge : null,
    flow: isRecord(raw.flow) ? flow(raw.flow) : null,
    issues: list(raw.issues).map(str),
    attention: raw.attention === true,
    template_draft: raw.template_draft === true,
  };
}

function turnOf(raw: Record<string, unknown>): TurnJson {
  return { session: str(raw.session), since: num(raw.since) ?? 0, seen: num(raw.seen) ?? 0 };
}

function archived(raw: Record<string, unknown>): ArchivedTicketJson {
  return {
    ticket: str(raw.ticket),
    parent: str(raw.parent),
    phase: num(raw.phase),
    title: str(raw.title),
    project: str(raw.project),
    path: str(raw.path),
    started_at: str(raw.started_at),
    completed_at: str(raw.completed_at),
    merged_sha: str(raw.merged_sha),
    cancelled_at: str(raw.cancelled_at),
    cancel_reason: str(raw.cancel_reason),
  };
}

function flow(raw: Record<string, unknown>): FlowJson | null {
  const path = str(raw.path);
  if (path === "") {
    return null;
  }
  return {
    path,
    rel: str(raw.rel),
    tree: str(raw.tree),
    exists: raw.exists === true,
    linked: raw.linked === true,
    locked: raw.locked === true,
    lock_kind: raw.lock_kind === "doing" || raw.lock_kind === "review" ? raw.lock_kind : null,
    draft: isRecord(raw.draft) ? flowDraft(raw.draft) : null,
  };
}

function flowDraft(raw: Record<string, unknown>): FlowDraftJson | null {
  const path = str(raw.path);
  if (path === "") {
    return null;
  }
  return { path, rel: str(raw.rel), exists: raw.exists === true, linked: raw.linked === true, differs: raw.differs === true };
}

function seenIn(value: unknown): readonly SeenInJson[] {
  return list(value)
    .filter(isRecord)
    .map((s) => ({ tree: str(s.tree), state: str(s.state), path: str(s.path) }));
}

function proposal(raw: Record<string, unknown>): ProposalJson | null {
  const state = str(raw.state);
  if (state !== "todo" && state !== "review") {
    return null;
  }
  return { state, tree: str(raw.tree), tree_root: str(raw.tree_root), path: str(raw.path), has_plan: raw.has_plan === true };
}

function parent(raw: Record<string, unknown>): ParentJson {
  return {
    ticket: str(raw.ticket),
    closed: raw.closed === true,
    stage: str(raw.stage),
    plan: list(raw.plan),
    feedback: Array.isArray(raw.feedback) ? raw.feedback : null,
    plans: readPlans(raw.plans),
    close_early: isRecord(raw.close_early) ? raw.close_early : null,
    ready: isRecord(raw.ready) ? raw.ready : null,
    phases: list(raw.phases).filter(isRecord).map(phase),
  };
}

function phase(raw: Record<string, unknown>): PhaseJson {
  const state = str(raw.state);
  const marks: Record<string, Record<string, unknown>> = {};
  if (isRecord(raw.marks)) {
    for (const [kind, value] of Object.entries(raw.marks)) {
      marks[kind] = isRecord(value) ? value : {};
    }
  }
  const states: Record<string, string> = {};
  if (isRecord(raw.states)) {
    for (const [id, value] of Object.entries(raw.states)) {
      states[id] = str(value);
    }
  }
  return {
    number: num(raw.number) ?? 0,
    type: str(raw.type),
    title: str(raw.title),
    label: str(raw.label) || String(num(raw.number) ?? ""),
    state: state === "active" || state === "ended" ? state : "planned",
    tickets: list(raw.tickets).map(str),
    states,
    marks,
    review_required: raw.review_required === true,
    gate_closed: raw.gate_closed === true,
    review_waiting: raw.review_waiting === true,
    deferred: raw.deferred === true,
    review_at: num(raw.review_at),
    covers: list(raw.covers).map((c) => num(c) ?? 0),
    risk: isRecord(raw.risk) ? raw.risk : null,
    risk_escalates: raw.risk_escalates === true,
    risk_line: str(raw.risk_line),
    manual: str(raw.manual),
    review_confirm: reviewConfirmOf(raw.review_confirm),
  };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function list(value: unknown): readonly unknown[] {
  return Array.isArray(value) ? value : [];
}

function str(value: unknown): string {
  if (typeof value === "string") {
    return value;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return "";
}

function num(value: unknown): number | null {
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}
