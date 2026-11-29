/**
 * 画面と service worker のあいだの約束。
 *
 * PAT を読むのは service worker だけ。画面は PAT を受け取らず、ホストの API は名前で限った
 * 操作を頼む。PAT を書く・消すのは設定画面からだけ受ける。送り手は拡張の自分のページに限り、
 * 他の拡張・ウェブページからの呼び出し（`onMessageExternal`）は受けない。
 *
 * レビュー済みのために MR のスレッドとレビューの応答（`reviewReplies`。読みは ccnavi の `copy`）と、依頼の後の変更の
 * 一覧（`compareFiles`）を読む。どちらも読むだけ。
 *
 * 書く操作 `commit` を受ける。受けるのはボードからだけで、設定画面で登録したリポジトリだけに
 * 書く。書く先が予約の名前（`main`・`master`・`develop`・`release*`）か統合先の名前（ボードの値を信頼せず
 * 自分で引く）なら断り、書くパスは置き場（既定に固定。統合先の `.claude/settings.json` は読まない）の下に限る
 * （ccnavi も同じ検査をする。画面で XSS が起きても書く先を広げないための二重の確認）。PAT の期限は、
 * GitHub なら応答ヘッダから、GitLab なら `GET /personal_access_tokens/self` から読んで記録し、画面へは期限だけを返す。
 * GitLab に問い合わせるのは 1 日 1 回。
 *
 * GitLab（`gitlab.ts`）も同じ操作の名前で受ける。`commit` の答えは `{oid, parent}` で、`parent` は
 * ホストが実際に積んだ先。GitHub では `expectedHeadOid` で読んだ先頭に決まり、GitLab では事後に確かめる。
 * 「始める」のために、読む操作 `issues` と、ボードからだけ受ける `createBranch` も受ける。`createBranch` は
 * 登録したリポジトリの統合先の今の先頭から、issue から決める形の名前でブランチを作り、予約の名前・統合先の名前は断る。
 * `ccnavi-start.sh` と同じ手順にそろえるため、既存の MR を探す・採用を確かめる読み取り（`listOpenMrs`・`listMergedMrs`）と、
 * ブランチを作った後の初期コミット（`startCommit`）・Draft の MR の作成（`createDraftMr`）も受ける。後の 2 つは
 * `createBranch` と同じく、ボードからだけ・登録したリポジトリだけ・issue から決める形の名前だけで、
 * Draft の MR は統合先へ向け、本文は `Closes #<番号>` に限る。
 *
 * decide のホスト書き込み（`replyThread`・`resolveThread`・`createIssue`・`findIssue`・`postComment`・`commentIssue`）も、
 * ボードからだけ・登録したリポジトリだけで受ける。受けるのはスレッドへの返信と解決、issue の作成と検索、
 * MR へのコメントだけで、thread id は API の経路と GraphQL に使える字、タイトルは 1 行、本文は字数の上限を検査する。
 * 作る issue には assignee・labels・milestone を付けない。GitHub のスレッドは、登録したリポジトリのその MR のものかを確かめてから書く。
 * 本文は、コードフェンスの外にある quick action（GitLab）とメンションを無害にしてから送る。
 * 書く前の確かめの応答 `writeReplies`（読みは ccnavi の `write-info`）と `issueComments` は読むだけ（登録したリポジトリだけ）。
 */
import { expiryNotice, parseManual, type Notice, type TokenMeta } from "./expiry.js";
import * as github from "./github.js";
import * as gitlab from "./gitlab.js";
import { DEFAULT_PLACES, PROTECTED, writeRefusal } from "./guard.js";
import type { Host } from "./hosts.js";
import { repoKey, type RepoConfig } from "./settings.js";

export type HostOp =
  | "repoInfo"
  | "branchHead"
  | "recentRefs"
  | "pathObjects"
  | "tree"
  | "blobs"
  | "viewer"
  | "pullApprovals"
  | "commitParents"
  | "reviewReplies"
  | "compareFiles"
  | "pathCommitTime"
  | "issues"
  | "branchNames"
  | "createBranch"
  | "listOpenMrs"
  | "listMergedMrs"
  | "startCommit"
  | "createDraftMr"
  | "replyThread"
  | "resolveThread"
  | "createIssue"
  | "findIssue"
  | "postComment"
  | "commentIssue"
  | "writeReplies"
  | "issueComments"
  | "commit";

export type Request =
  | { readonly kind: "token.set"; readonly host: string; readonly token: string; readonly expires?: string }
  | { readonly kind: "token.clear"; readonly host: string }
  | { readonly kind: "token.status"; readonly host: string }
  | { readonly kind: "host"; readonly host: string; readonly op: HostOp; readonly args: readonly unknown[] };

export type Response =
  | { readonly ok: true; readonly value: unknown; readonly counter?: github.Counter }
  | { readonly ok: false; readonly error: string; readonly status?: number };

export interface Sender {
  readonly id?: string;
  readonly url?: string;
}

/** 送り手が拡張の自分のページか。`options` を真にすると設定画面だけ */
export function trustedSender(sender: Sender, extensionId: string, base: string, options = false): boolean {
  if (sender.id !== extensionId || typeof sender.url !== "string") {
    return false;
  }
  let url: URL;
  try {
    url = new URL(sender.url);
  } catch {
    return false;
  }
  const origin = new URL(base).origin;
  if (url.origin !== origin) {
    return false;
  }
  return !options || url.pathname === "/options.html";
}

function fromBoard(sender: Sender): boolean {
  try {
    return new URL(sender.url ?? "").pathname === "/board.html";
  } catch {
    return false;
  }
}

export interface Deps {
  /** 通信先の一覧（ビルドに埋め込んだものと、設定画面で足したもの）。頼みのたびに読む */
  getHosts(): Promise<readonly Host[]>;
  /** 同梱の ccnavi の互換の版（「始める」の前に統合先の CCNAVI_COMPAT と比べる。無ければ比べずに断る） */
  readonly compat?: number;
  readonly extensionId: string;
  readonly base: string;
  readonly fetch: github.Fetch;
  getToken(host: string): Promise<string>;
  setToken(host: string, token: string): Promise<void>;
  clearToken(host: string): Promise<void>;
  /** PAT の期限の記録。PAT そのものとは別のキーに置く */
  getMeta(host: string): Promise<TokenMeta>;
  /** 設定画面で登録したリポジトリ（書く頼みはここにあるものだけ受ける） */
  getRepos(): Promise<RepoConfig[]>;
  /** 待つ（レート制限の Retry-After）。無ければ実物の時計 */
  readonly sleep?: (ms: number) => Promise<void>;
  setMeta(host: string, meta: TokenMeta): Promise<void>;
  /** 今の時刻（期限の比べ） */
  now(): Date;
}

/** `token.status` の答え。PAT そのものは入れない */
export interface TokenStatus {
  readonly set: boolean;
  readonly notice: Notice | null;
}

const TOKEN = /^[A-Za-z0-9_\-.]{8,255}$/;
/** 1 コミットで書くファイルの上限と、1 ファイルの大きさの上限（base64 の字数） */
const MAX_FILES = 200;
const MAX_CONTENTS = 4 * 1024 * 1024;
/** コミットの見出しと本文の字数の上限。見出しは件数にまとめ、全件は本文に書く（write.ts） */
export const MAX_HEADLINE = 200;
const MAX_BODY = 64 * 1024;
const BASE64 = /^[A-Za-z0-9+/]*={0,2}$/;

/** ホストへ書く操作。ボードからだけ、登録したリポジトリだけに受ける */
const WRITE_OPS: ReadonlySet<string> = new Set([
  "commit",
  "createBranch",
  "startCommit",
  "createDraftMr",
  "replyThread",
  "resolveThread",
  "createIssue",
  "findIssue",
  "postComment",
  "commentIssue",
]);

/** decide のホスト書き込みの引数（owner と repo のあと）の検査。形が悪ければ投げる */
function hostWriteArgs(op: string, lab: boolean, rest: readonly unknown[]) {
  const thread = (v: unknown) => (lab ? gitlab.checkDiscussionId(v) : github.checkThreadId(v));
  // 外から来た本文は、フェンスの外の quick action（GitLab）とメンションを無害にしてから送る
  const text = (v: unknown, what: string) => github.neutralize(github.checkWriteText(v, what), lab);
  switch (op) {
    case "replyThread":
      return { mr: github.checkNumber(rest[0], "MR の番号"), thread: thread(rest[1]), body: text(rest[2], "返信の本文") };
    case "resolveThread":
      return { mr: github.checkNumber(rest[0], "MR の番号"), thread: thread(rest[1]) };
    case "createIssue":
      return { title: github.neutralize(github.checkTitle(rest[0]), false), body: text(rest[1], "issue の本文") };
    case "findIssue":
      return { marker: github.checkMarker(rest[0]) };
    case "postComment":
      return { mr: github.checkNumber(rest[0], "MR の番号"), body: text(rest[1], "コメントの本文") };
    case "commentIssue":
      return { issue: github.checkNumber(rest[0], "issue の番号"), body: text(rest[1], "コメントの本文") };
    default:
      throw new Error(`未対応の操作です：${op}`);
  }
}

async function hostOf(deps: Deps, id: unknown): Promise<Host> {
  const host = (await deps.getHosts()).find((h) => h.id === id);
  if (!host) {
    throw new github.HostError(`通信先に含まれないホストです（一覧にない、または設定画面で追加されていません）：${String(id)}`);
  }
  return host;
}

/** 1 つの頼みに答える。例外は投げず、`ok: false` で返す */
export async function dispatch(message: unknown, sender: Sender, deps: Deps): Promise<Response> {
  try {
    const msg = message as Request;
    if (!msg || typeof msg !== "object" || typeof msg.kind !== "string") {
      return { ok: false, error: "要求の形が正しくありません" };
    }
    if (!trustedSender(sender, deps.extensionId, deps.base, msg.kind === "token.set" || msg.kind === "token.clear")) {
      return { ok: false, error: "この送り手からの要求は受け付けません" };
    }
    if (msg.kind === "host" && WRITE_OPS.has(String(msg.op)) && !fromBoard(sender)) {
      return { ok: false, error: "書き込みの要求はボードからのみ受け付けます" };
    }
    const host = await hostOf(deps, msg.host);
    switch (msg.kind) {
      case "token.set": {
        if (typeof msg.token !== "string" || !TOKEN.test(msg.token)) {
          return { ok: false, error: "PAT の形が正しくありません（英数字と _ - . で 8〜255 字）" };
        }
        const manual = msg.expires === undefined || msg.expires === "" ? "" : parseManual(msg.expires);
        if (msg.expires !== undefined && msg.expires !== "" && !manual) {
          return { ok: false, error: "期限は YYYY-MM-DD の形式で入力してください" };
        }
        await deps.setToken(host.id, msg.token);
        // 差し替えたら、前のトークンの期限は破棄する（ホストの応答で読み直す）
        await deps.setMeta(host.id, manual ? { manual } : {});
        return { ok: true, value: null };
      }
      case "token.clear":
        await deps.clearToken(host.id);
        await deps.setMeta(host.id, {});
        return { ok: true, value: null };
      case "token.status": {
        const set = (await deps.getToken(host.id)) !== "";
        const status: TokenStatus = { set, notice: set ? expiryNotice(host.id, await deps.getMeta(host.id), deps.now()) : null };
        return { ok: true, value: status };
      }
      case "host":
        return await hostCall(host, msg.op, msg.args, deps);
      default:
        return { ok: false, error: "未対応の種類の要求です" };
    }
  } catch (err) {
    const e = err as { message?: string; status?: number };
    // 画面へ返すだけでなく、想定していない失敗（`HostError` ではないもの）は service worker のコンソールにも残す
    // （開発用ツールと実機の試験が拾える）。`HostError` は画面に出る想定の失敗なので残さない。PAT の値は文面に入れない
    if (!(err instanceof github.HostError)) {
      const sent = (message as { token?: unknown } | null)?.token;
      const said = e.message ?? String(err);
      console.error(`ccnavi: 要求に失敗: ${typeof sent === "string" && sent !== "" ? said.replaceAll(sent, "[PAT]") : said}`);
    }
    return { ok: false, error: e.message ?? String(err), status: e.status };
  }
}

async function hostCall(host: Host, op: unknown, args: unknown, deps: Deps): Promise<Response> {
  if (!Array.isArray(args)) {
    return { ok: false, error: "args が配列ではありません" };
  }
  const token = await deps.getToken(host.id);
  if (!token) {
    return { ok: false, error: `${host.id} の PAT が登録されていません。設定画面で登録してください`, status: 401 };
  }
  const counter: github.Counter = { rest: 0, graphql: 0 };
  const seen = { expiration: "" };
  const client: github.Client = { host, token, fetch: deps.fetch, counter, seen, sleep: deps.sleep };
  let gitlabOk = false;
  try {
    const res = await hostOp(client, op, args, counter, deps);
    gitlabOk = res.ok && host.kind === "gitlab";
    return res;
  } finally {
    // 応答から期限を読めたら記録する（ホストの値が正）
    const iso = seen.expiration ? github.parseExpiration(seen.expiration) : "";
    if (iso) {
      const meta = await deps.getMeta(host.id);
      if (meta.host !== iso) await deps.setMeta(host.id, { ...meta, host: iso });
    }
    // GitLab の期限は、受けた頼みがホストに届いたときだけ聞く（断った頼みでは外へ出ない）
    if (gitlabOk) await gitlabExpiry(client, deps);
  }
}

const DAY_MS = 24 * 3600 * 1000;

/** GitLab の PAT の期限を 1 日 1 回聞いて記録する（読めなければ登録のときの日付のまま） */
async function gitlabExpiry(client: github.Client, deps: Deps): Promise<void> {
  const meta = await deps.getMeta(client.host.id);
  const last = meta.checked ? Date.parse(meta.checked) : NaN;
  if (!Number.isNaN(last) && deps.now().getTime() - last < DAY_MS) return;
  let iso = "";
  try {
    iso = await gitlab.tokenExpiry(client);
  } catch {
    iso = "";
  }
  await deps.setMeta(client.host.id, { ...meta, ...(iso ? { host: iso } : {}), checked: deps.now().toISOString() });
}

/** 書く頼みの断り（形が悪い・保護にヒットした）。書く流れはこれを「先頭が動いた」と取り違えない */
export const REFUSED = 400;

function refuse(error: string): Response {
  return { ok: false, error, status: REFUSED };
}

interface Addition extends github.FileAddition {
  /** GitLab の Commits API の action（作るか書き換えるか）。GitHub は使わない */
  readonly op?: "create" | "update";
  /** GitLab: そのファイルを最後に変えたと書き手が知っているコミット（元に戻すコミットに使う） */
  readonly last?: string;
}

function commitArgs(args: unknown[]) {
  const [, , branch, expected, headline, body, additions, deletions] = args;
  const name = github.checkBranch(branch);
  if (!Array.isArray(additions) || !Array.isArray(deletions) || additions.length + deletions.length > MAX_FILES) {
    throw new Error(`反映するファイルは ${MAX_FILES} 件までの配列で指定してください`);
  }
  if (additions.length + deletions.length === 0) throw new Error("反映する内容がありません");
  const adds: Addition[] = additions.map((x: unknown) => {
    const e = x as { path?: unknown; contents?: unknown; op?: unknown; last?: unknown };
    if (typeof e.contents !== "string" || e.contents.length > MAX_CONTENTS || !BASE64.test(e.contents)) {
      throw new Error("contents が base64 ではないか、大きすぎます");
    }
    if (e.op !== undefined && e.op !== "create" && e.op !== "update") throw new Error("op は create か update を指定してください");
    return { path: github.checkPath(e.path), contents: e.contents, ...(e.op ? { op: e.op } : {}), ...(e.last !== undefined ? { last: github.checkOid(e.last) } : {}) };
  });
  const dels = deletions.map((p: unknown) =>
    typeof p === "string" ? { path: github.checkPath(p) } : { path: github.checkPath((p as { path?: unknown })?.path), last: github.checkOid((p as { last?: unknown })?.last) },
  );
  if (typeof body !== "string" || body.length > MAX_BODY) throw new Error(`コミットの本文は ${MAX_BODY} 字までの文字列にしてください`);
  return { name, expected: github.checkOid(expected), headline: text(headline, "コミットの見出し", MAX_HEADLINE), body, adds, dels };
}

/** 設定画面で登録したリポジトリ（書く頼みと、レビュー済みの読み取りを受け付ける範囲） */
async function registeredRepo(deps: Deps, client: github.Client, o: string, r: string): Promise<RepoConfig | undefined> {
  return (await deps.getRepos()).find((x) => x.host === client.host.id && x.owner === o && x.repo === r);
}

async function registered(deps: Deps, client: github.Client, o: string, r: string): Promise<boolean> {
  return (await registeredRepo(deps, client, o, r)) !== undefined;
}

/** ホストの種類ごとの読み取り（書く頼みの保護が使う） */
function api(client: github.Client) {
  return client.host.kind === "gitlab" ? gitlab : github;
}

/**
 * 統合先の今の先頭（リモートに無ければ断る）。書く頼みでは先頭の値は使わず、統合先がリモートに
 * 在るかを確かめるためだけに呼ぶ
 */
async function integrationHead(client: github.Client, cfg: RepoConfig, integ: string): Promise<string> {
  const head = await api(client).branchHead(client, cfg.owner, cfg.repo, integ);
  if (head === null) throw new Error(`統合先 ${integ} がリモートに見つかりません`);
  return head;
}

/** プロジェクトのリポジトリのワークスペース（設定画面で登録したもの）の統合先の先頭 */
async function workspaceOf(deps: Deps, cfg: RepoConfig): Promise<{ client: github.Client; cfg: RepoConfig; integ: string; head: string }> {
  const ws = (await deps.getRepos()).find((x) => repoKey(x) === cfg.workspace && !x.project);
  if (!ws) throw new Error(`ワークスペースのリポジトリ ${cfg.workspace || "（未設定）"} が設定画面に登録されていません`);
  const host = await hostOf(deps, ws.host);
  const token = await deps.getToken(host.id);
  if (!token) throw new Error(`${host.id} の PAT が登録されていません`);
  const client: github.Client = { host, token, fetch: deps.fetch, counter: { rest: 0, graphql: 0 }, sleep: deps.sleep };
  const a = api(client);
  const integ = ws.integration || (await a.repoInfo(client, ws.owner, ws.repo)).defaultBranch;
  const head = await a.branchHead(client, ws.owner, ws.repo, integ);
  if (head === null) throw new Error(`ワークスペースの統合先 ${integ} がリモートに見つかりません`);
  return { client, cfg: ws, integ, head };
}

/** 統合先の先頭で読むファイルの本文（無ければ null） */
async function fileAt(client: github.Client, cfg: RepoConfig, head: string, path: string): Promise<string | null> {
  const a = api(client);
  const obj = (await a.pathObjects(client, cfg.owner, cfg.repo, head, [path]))[path];
  if (!obj) return null;
  if (obj.type !== "blob") throw new Error(`${path} を取得できません（ファイルではありません）`);
  const blob = (await a.blobs(client, cfg.owner, cfg.repo, [obj.oid]))[obj.oid];
  if (!blob || blob.binary || blob.text === null) throw new Error(`${path} を取得できません`);
  return blob.text;
}

/**
 * 大文字小文字をそろえる（「始める」の重なりの検査）。作る名前は ASCII の英数字と記号、それに NFKC で変わらない
 * 日本語の字（ひらがな・カタカナ・長音記号・CJK 統合漢字・々）に限る（`startName`・ccnavi の `ids.IDChars`）ので
 * ccnavi の casefold（`textutil.Casefold`）と同じ答えになる。比べる相手（ホストの既にあるブランチの名前）は ASCII とは限らないので、
 * 互換分解（NFKC）してからそろえ、`ﬁ`・`ſ` のように casefold で ASCII に変わる字も重なりとして拾う（厳しくする向き）
 */
function fold(text: string): string {
  return text.normalize("NFKC").toLowerCase();
}

/** 互換のマーカーのパス（ccnavi の `config.CompatFile`） */
const COMPAT_FILE = ".ccnavi/scripts/ccnavi-common.sh";

/**
 * 「始める」の前に service worker が統合先の今の先頭で確かめ直すもの（二重の確認）: クローズした識別子（`done/` の名前を
 * 大文字小文字をそろえて）と互換の版（ワークスペースの統合先の CCNAVI_COMPAT と同梱の版）。空なら作ってよい
 */
async function startGuard(deps: Deps, client: github.Client, cfg: RepoConfig, integ: string, head: string, name: string): Promise<string> {
  const ws = cfg.project ? await workspaceOf(deps, cfg) : { client, cfg, integ, head };
  const text = await fileAt(ws.client, ws.cfg, ws.head, COMPAT_FILE);
  const theirs = text === null ? null : Number(/^CCNAVI_COMPAT=(\d+)\s*$/m.exec(text)?.[1] ?? NaN);
  if (deps.compat === undefined || theirs === null || theirs !== deps.compat) {
    return `統合先の ccnavi の互換の版（${theirs ?? "なし"}）と、この拡張の互換の版（${deps.compat ?? "不明"}）が異なるため、親ブランチを作成できません。拡張か、リポジトリの ccnavi を更新してください`;
  }
  const a = api(client);
  const done = `${DEFAULT_PLACES.approved}/done`;
  const obj = (await a.pathObjects(client, cfg.owner, cfg.repo, head, [done]))[done];
  if (obj && obj.type === "tree") {
    const entries = client.host.kind === "gitlab" ? await gitlab.tree(client, cfg.owner, cfg.repo, obj.oid, head, done) : await github.tree(client, cfg.owner, cfg.repo, obj.oid);
    const folded = fold(name);
    const hit = entries.find((e) => !e.path.includes("/") && fold(e.path) === `${folded}.md`);
    if (hit) return `${name} は統合先 ${integ} の done/ でクローズ済みです（クローズ済みの識別子は再利用できません）`;
  }
  return "";
}

/** 識別子に使える日本語の字（ccnavi の `ids.JAChars` と同じ文字クラス） */
const JA = "\\u3005\\u3041-\\u3096\\u30a1-\\u30fa\\u30fc\\u4e00-\\u9fff";
/** issue から作る親の識別子の形（`<先頭の語>-<番号>-<slug>`。ccnavi の `ids` の形と同じ） */
const ISSUE_BRANCH = new RegExp(`^(?<prefix>[a-z][a-z0-9]*)-[1-9][0-9]*-(?<slug>[A-Za-z0-9${JA}][A-Za-z0-9._\\-${JA}]*)$`, "u");
/** 先頭の語に使えない名前（統合先や保護されたブランチ。ccnavi の `config.ReservedBranchIDs`） */
const RESERVED_PREFIXES = new Set(["main", "master", "develop", "release"]);
/** 識別子の長さの上限（ccnavi の `ids.MaxIDLength`） */
const MAX_ID_LENGTH = 64;

/**
 * 「始める」で作るブランチの名前の形（issue から決める形）。プロジェクトなら slug の頭に `<名前>-`。
 * 名前は ccnavi が issue のタイトルから作るが、タイトルは誰でも書けるので、ここでも字と形を確かめ直す（二重の確認）
 */
function startName(name: unknown, cfg: RepoConfig): string {
  const branch = github.checkBranch(name);
  const m = ISSUE_BRANCH.exec(branch);
  const prefix = m?.groups?.prefix ?? "";
  const slug = m?.groups?.slug ?? "";
  const ok =
    m !== null &&
    branch === branch.normalize("NFC") &&
    [...branch].length <= MAX_ID_LENGTH &&
    !RESERVED_PREFIXES.has(prefix) &&
    !/-[0-9]{2}$/.test(branch) &&
    (cfg.project ? slug.startsWith(`${cfg.project}-`) : true);
  if (!ok) {
    throw new Error(
      `${branch} は、issue から作る親のブランチの名前の形（${cfg.project ? `<先頭の語>-<番号>-${cfg.project}-<slug>` : "<先頭の語>-<番号>-<slug>"}）になっていません`,
    );
  }
  return branch;
}

function text(value: unknown, what: string, max: number): string {
  if (typeof value !== "string" || value === "" || value.length > max || /[\x00-\x1f\x7f]/.test(value)) {
    throw new github.HostError(`${what}を取得できません`);
  }
  return value;
}

/** 検査の済んだ引数でホストへ書く */
async function hostWrite(client: github.Client, op: string, o: string, r: string, w: Record<string, unknown>): Promise<unknown> {
  const lab = client.host.kind === "gitlab";
  switch (op) {
    case "replyThread":
      return lab
        ? await gitlab.replyDiscussion(client, o, r, w.mr as number, w.thread as string, w.body as string)
        : await github.replyThread(client, w.thread as string, w.body as string);
    case "resolveThread":
      if (lab) await gitlab.resolveDiscussion(client, o, r, w.mr as number, w.thread as string);
      else await github.resolveThread(client, w.thread as string);
      return null;
    case "createIssue":
      return lab ? await gitlab.createIssue(client, o, r, w.title as string, w.body as string) : await github.createIssue(client, o, r, w.title as string, w.body as string);
    case "findIssue":
      return lab ? await gitlab.findIssueByMarker(client, o, r, w.marker as string) : await github.findIssueByMarker(client, o, r, w.marker as string);
    case "commentIssue":
      return lab ? await gitlab.issueNote(client, o, r, w.issue as number, w.body as string) : await github.issueComment(client, o, r, w.issue as number, w.body as string, "issue");
    default:
      return lab ? await gitlab.mrNote(client, o, r, w.mr as number, w.body as string) : await github.issueComment(client, o, r, w.mr as number, w.body as string);
  }
}

async function hostOp(client: github.Client, op: unknown, args: unknown[], counter: github.Counter, deps: Deps): Promise<Response> {
  const [owner, repo, a, b, c] = args as unknown[];
  const lab = client.host.kind === "gitlab";
  const o = lab ? gitlab.checkNamespace(owner) : github.checkName(owner, "owner");
  const r = github.checkName(repo, "repo");
  const x = api(client);
  // 読み取りも、設定画面で登録したリポジトリ（プロジェクトのワークスペースも登録したもの）だけ受ける
  const known = await registeredRepo(deps, client, o, r);
  if (!known) {
    const writing = WRITE_OPS.has(String(op));
    const why = `${o}/${r} は設定画面に登録されていないリポジトリのため、${writing ? "書き込めません" : "読み取れません"}`;
    return writing ? refuse(why) : { ok: false, error: why };
  }
  let value: unknown;
  switch (op) {
    case "repoInfo":
      value = await x.repoInfo(client, o, r);
      break;
    case "branchHead":
      value = await x.branchHead(client, o, r, github.checkBranch(a));
      break;
    case "recentRefs": {
      if (typeof a !== "string" || Number.isNaN(Date.parse(a))) {
        return { ok: false, error: "since が日時ではありません" };
      }
      value = await x.recentRefs(client, o, r, new Date(a));
      break;
    }
    case "pathObjects": {
      if (!Array.isArray(b) || b.length > 20) {
        return { ok: false, error: "paths は 20 件までの配列で指定してください" };
      }
      value = await x.pathObjects(client, o, r, github.checkOid(a), b.map(github.checkPath));
      break;
    }
    case "tree":
      // GitLab は tree の sha でなく、コミット（b）とパス（c）で引く
      value = lab
        ? await gitlab.tree(client, o, r, github.checkOid(a), github.checkOid(b), github.checkPath(c))
        : await github.tree(client, o, r, github.checkOid(a));
      break;
    case "blobs": {
      if (!Array.isArray(a)) {
        return { ok: false, error: "oids が配列ではありません" };
      }
      value = await x.blobs(client, o, r, a.map(github.checkOid));
      break;
    }
    case "viewer":
      value = await x.viewer(client);
      break;
    case "pullApprovals":
      value = await x.pullApprovals(client, o, r, github.checkBranch(a));
      break;
    case "commit": {
      // 書く頼みの形が悪ければ 400 で断る（書く流れは「先頭が動いた」と取り違えずに原因を言う）
      let checked: ReturnType<typeof commitArgs>;
      try {
        checked = commitArgs(args);
      } catch (err) {
        return refuse((err as Error).message);
      }
      // 書く先の保護: 登録したリポジトリだけ。統合先の名前はボードの値を信頼せず自分で引き、
      // 置き場のパスは既定に固定する（ボードの値も統合先の `.claude/settings.json` も読まない）
      const cfg = await registeredRepo(deps, client, o, r);
      if (!cfg) return refuse(`${o}/${r} は設定画面に登録されていないリポジトリのため、書き込めません`);
      const integ = cfg.integration || (await x.repoInfo(client, o, r)).defaultBranch;
      try {
        await integrationHead(client, cfg, integ);
      } catch (err) {
        return refuse(`統合先 ${integ} を取得できないため、書き込めません（${(err as Error).message}）`);
      }
      const why = writeRefusal(checked.name, integ, [...checked.adds.map((e) => e.path), ...checked.dels.map((d) => d.path)], DEFAULT_PLACES);
      if (why) return refuse(why);
      if (lab) {
        if (checked.adds.some((e) => !e.op)) return refuse("GitLab へ反映するときは、作成か書き換えか（op）の指定が必要です");
        const actions: gitlab.GitLabAction[] = [
          ...checked.adds.map((e) => ({ op: e.op as "create" | "update", path: e.path, contents: e.contents, ...(e.last ? { last: e.last } : {}) })),
          ...checked.dels.map((d) => ({ op: "delete" as const, path: d.path, ...(d.last ? { last: d.last } : {}) })),
        ];
        value = await gitlab.createCommit(client, o, r, checked.name, checked.expected, checked.headline, checked.body, actions);
      } else {
        const oid = await github.createCommit(
          client,
          o,
          r,
          checked.name,
          checked.expected,
          checked.headline,
          checked.body,
          checked.adds.map((e) => ({ path: e.path, contents: e.contents })),
          checked.dels.map((d) => d.path),
        );
        // expectedHeadOid で書いたので、親は読んだ先頭に決まる
        value = { oid, parent: checked.expected };
      }
      break;
    }
    case "commitParents":
      value = await x.commitParents(client, o, r, github.checkOid(a));
      break;
    case "reviewReplies":
      // レビュー済み: MR のスレッドとレビューを取得する。読むだけ。登録したリポジトリだけ
      if (!(await registered(deps, client, o, r))) return { ok: false, error: `${o}/${r} は設定画面に登録されていないリポジトリのため、読み取れません` };
      value = await x.reviewReplies(client, o, r, github.checkBranch(a));
      break;
    case "compareFiles":
      if (!(await registered(deps, client, o, r))) return { ok: false, error: `${o}/${r} は設定画面に登録されていないリポジトリのため、読み取れません` };
      value = await x.compareFiles(client, o, r, github.checkOid(a), github.checkOid(b));
      break;
    case "pathCommitTime":
      // 手で done/ に動かした子の移動の時刻: ブランチ a のパス b を最初に加えたコミットの時刻。読むだけ
      if (!(await registered(deps, client, o, r))) return { ok: false, error: `${o}/${r} は設定画面に登録されていないリポジトリのため、読み取れません` };
      value = await x.pathCommitTime(client, o, r, github.checkBranch(a), github.checkPath(b));
      break;
    case "branchNames":
      value = await x.branchNames(client, o, r);
      break;
    case "issues":
      // 「始める」: 開いた issue の一覧。読むだけ。登録したリポジトリだけ
      if (!(await registered(deps, client, o, r))) return { ok: false, error: `${o}/${r} は設定画面に登録されていないリポジトリのため、読み取れません` };
      value = await x.issues(client, o, r);
      break;
    case "createBranch": {
      // 「始める」: 親のブランチを統合先の今の先頭から作る。初期コミットと Draft の MR は別の操作（startCommit・createDraftMr）
      const cfg = await registeredRepo(deps, client, o, r);
      if (!cfg) return refuse(`${o}/${r} は設定画面に登録されていないリポジトリのため、ブランチを作成できません`);
      let name: string;
      try {
        name = startName(a, cfg);
      } catch (err) {
        return refuse((err as Error).message);
      }
      const integ = cfg.integration || (await x.repoInfo(client, o, r)).defaultBranch;
      if (PROTECTED.test(name) || name.toLowerCase() === integ.toLowerCase()) {
        return refuse(`${name} は保護されたブランチまたは統合先の名前のため、作成できません`);
      }
      const head = await x.branchHead(client, o, r, integ);
      if (head === null) return refuse(`統合先 ${integ} がリモートに見つかりません`);
      if (github.checkOid(b) !== head) return refuse(`統合先 ${integ} の先頭が、ボードで取得した時点から更新されています。ボードを更新してから、もう一度開始してください`);
      // 統合先の今の先頭で確かめ直す（ccnavi の答えを信頼しない）: 大文字小文字をそろえた重なり・クローズした識別子・互換の版
      const folded = fold(name);
      const same = (await x.branchNames(client, o, r)).filter((n) => fold(n) === folded);
      if (same.length > 0) return refuse(`${name} は既にあります（${same.join(", ")}）`);
      let guard: string;
      try {
        guard = await startGuard(deps, client, cfg, integ, head, name);
      } catch (err) {
        return refuse(`統合先 ${integ} を確認できないため、作成できません（${(err as Error).message}）`);
      }
      if (guard) return refuse(guard);
      value = { name, head: await x.createBranch(client, o, r, name, head) };
      break;
    }
    case "replyThread":
    case "resolveThread":
    case "createIssue":
    case "findIssue":
    case "commentIssue":
    case "postComment": {
      // decide: ホストへ書く。引数の形が悪ければ 400 で断る（書く流れは原因を言って止める）
      let w: ReturnType<typeof hostWriteArgs>;
      try {
        w = hostWriteArgs(op, lab, [a, b, c]);
      } catch (err) {
        return refuse((err as Error).message);
      }
      // GitHub のスレッドは node id だけで指せるので、登録したリポジトリのこの MR のものかを確かめてから書く
      if (!lab && (op === "replyThread" || op === "resolveThread")) {
        const wt = w as { mr: number; thread: string };
        if (!(await github.threadBelongs(client, wt.thread, o, r, wt.mr))) return refuse(`スレッドが ${o}/${r} の #${wt.mr} のものではないため、書き込めません`);
      }
      value = await hostWrite(client, op, o, r, w as Record<string, unknown>);
      break;
    }
    case "issueComments":
      // decide: issue の続きのコメントが付いているかを見る。読むだけ
      value = await x.issueComments(client, o, r, github.checkNumber(a, "issue の番号"));
      break;
    case "writeReplies":
      // decide: 書く前の確かめ。読むだけ（登録したリポジトリだけ）
      value = await x.writeReplies(client, o, r, github.checkNumber(a, "MR の番号"));
      break;
    case "listOpenMrs":
      // 「始める」: issue を閉じる開いた MR を探す。読むだけ。閉じる語の読み方がホストで違うので、ホストの種類も返す
      value = { host: client.host.kind, mrs: await x.listOpenMrs(client, o, r) };
      break;
    case "listMergedMrs":
      // 「始める」: 採用する MR のブランチと同じ名前のマージ済み MR があるか。読むだけ
      value = await x.listMergedMrs(client, o, r, github.checkBranch(a));
      break;
    case "startCommit": {
      // 「始める」: 作ったばかりの親のブランチに初期コミットを積む（GitHub は差分のないブランチから PR を作れない）
      const cfg = known;
      let name: string;
      try {
        name = startName(a, cfg);
      } catch (err) {
        return refuse((err as Error).message);
      }
      const integ = cfg.integration || (await x.repoInfo(client, o, r)).defaultBranch;
      if (PROTECTED.test(name) || name.toLowerCase() === integ.toLowerCase()) {
        return refuse(`${name} は保護されたブランチまたは統合先の名前のため、書き込めません`);
      }
      // 積んでよいのは、作ったばかりの（統合先の先頭のまま動いていない）ブランチだけ
      const now = await x.branchHead(client, o, r, name);
      if (now === null || now !== github.checkOid(b)) return refuse(`${name} の先頭が、作成した時点から更新されているため、初期コミットを作成できません`);
      value = await x.startCommit(client, o, r, name, "chore: 作業を開始する");
      break;
    }
    case "createDraftMr": {
      // 「始める」: Draft の MR を作る。統合先へ向け、本文は Closes #<番号> だけ
      const cfg = known;
      let name: string;
      try {
        name = startName(a, cfg);
      } catch (err) {
        return refuse((err as Error).message);
      }
      const integ = cfg.integration || (await x.repoInfo(client, o, r)).defaultBranch;
      if (PROTECTED.test(name) || name.toLowerCase() === integ.toLowerCase()) {
        return refuse(`${name} は保護されたブランチまたは統合先の名前のため、MR を作成できません`);
      }
      if (b !== integ) return refuse(`MR のマージ先は統合先 ${integ} に限ります（${String(b)} は指定できません）`);
      const title = text(c, "MR のタイトル", 250);
      const body = (args as unknown[])[5];
      if (typeof body !== "string" || !/^Closes #[1-9][0-9]{0,8}$/.test(body)) return refuse("MR の本文は Closes #<issue の番号> に限ります");
      value = await x.createDraftMr(client, o, r, name, integ, title, body);
      break;
    }
    default:
      return { ok: false, error: `未対応の操作です：${String(op)}` };
  }
  return { ok: true, value, counter };
}
