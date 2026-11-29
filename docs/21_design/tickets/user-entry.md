---
type: design
title: 9.18 ユーザ専用の入口
description: ユーザだけが打つ操作を表 1 つで定義し、ccnavi user の入口・ccnavi-user-*.sh・hook の止め・実行ファイルの読み替えと断り・ターミナル要求をその表から作る仕組み
tags: [design-doc, ticket, approval, selfguard]
keywords: [ユーザ専用, user, 入口, 表, useronly, ccnavi-user, hook, 読み替え, 断り, ターミナル要求, 互換, user-entry]
---

[設計書の入口](../../20_design.md) > [9. チケット制御](../tickets.md)

### 9.18 ユーザ専用の入口

ユーザだけが実行する操作（承認・レビュー済みの記録・早めにクローズする・記録の削除・保護対象の取り込み（handoff）・共通設定のミラーの同期（mirror）・承認済みチケットの push・
残った指摘の対応方針・子のブランチの削除）が、どの入口にあるかと、hook と実行ファイルがそれをどう止めるかを書く。
止める判定の細部は [9.5](judging-by-path.md)、承認の手順は [9.4](approval.md)、ターミナル要求は 9.4、`handoff` の中身は [9.19](handoff.md)、`mirror` の中身は [11.12](../multi-repo/distribute-common.md)。

#### 表が正本

何がユーザ専用かは `go/internal/tickets/model/useronly` の表だけが持つ。ほかの場所に手書きの一覧や正規表現は置かない。

| 表 | 持つもの |
|---|---|
| `Op` | ターミナルの前のユーザを求める操作の名前（型。`approve`・`reviewed`・`close-early`・`prune`・`handoff`・`mirror`） |
| `flags` | 実行ファイル（`where` が空）と sh スクリプト（`where` がスクリプトの名前）のオプション。実行ファイルを直に呼ぶ形として止めるか（`cli`）、所属するグループ、`user` の外で断るか（`gated`）、`--preview` と一緒なら断らないか（`unlessPreview`）、`--preview` を単独の語として隣に置いた見るだけの形を通すか（`previewExempt`） |
| `subs` | 実行ファイルを直に呼ぶ形のサブコマンド（`ticket`・`review`・`sync`・`worktree`・`ops`。`ops` は書き込む副命令だけを止め、読むだけの `pending`・`show`・`reconcile` は通す） |
| `boardCombos` | チケット管理画面で押した操作の、オプションの組み合わせ。どのグループからも 1 つずつがコマンド行に並んだら止める。語のグループ `user-board-verb` に `handoff` を含む。`--via`（グループ `via`）と `board` の語（グループ `board`）の組は、`user` を伴わなくても止める |
| `verbs` | `ccnavi user <操作>` の読み替え。操作の語、読み替えた先の内部のオプション、`Op`、値を取るか、ユーザが打つ入口の sh（`Verb.Script`）、実行ファイルがターミナルを求めるときに標準エラーへ出す表示名（`terminal`。ユーザが打つ sh の名前） |
| `wrapperOptions` | sh と拡張が先に付ける値つきのオプション（`--root`・`--cwd`・`--record-writes`・`--record-tree`・`--entry`） |

表から作られるもの: hook の正規表現とオプションの一覧（`useronly`）、実行ファイルの読み替えと断り（`Rewrite`・`Refused`）、
ターミナル要求のときの表示名（`terminal`）。操作を足すときは、この表の行を直す。

実行ファイルを通さず sh が呼ぶだけの操作（`ticket start/finish/cancel/approval-request/consolidate/record-risk/prepare/requested/confirm/ready`、`review confirm`、
`sync tidy`、`worktree retire/branch`）は `ccnavi user` に入れず、`subs` に置く。

#### `ccnavi user` の入口

ユーザだけが打つ実行ファイルの操作は `ccnavi user <操作>` に集まる。`user` は `wrapperOptions` を読み飛ばした後の最初の語で、ASCII の大文字小文字は区別しない。
比べるのはコマンドの語なので `casefold` は使わず、ASCII の大文字だけを小文字にする（`casefold` は `ſ`（U+017F）を `s` に、`ﬀ`（U+FB00）を `ff` にする）。
`user` の位置か操作の位置に ASCII でない語があり、互換の読み（NFKC と casefold）で入口の語になるなら（`uſer`・`handoﬀ`）、`useronly.EntryError` で断る。
先頭の `--` は読み飛ばさず、実行ファイルは名前空間として扱わない。

| 操作 | 内部の形 |
|---|---|
| `user agree [識別子…]` | `--agree` |
| `user reviewed <N>` | `--reviewed <N>` |
| `user close-early` | `--close-early` |
| `user prune` | `--prune` |
| `user handoff [<相対パス>…]` | `--handoff [<相対パス>…]` |
| `user mirror [<プロジェクト名>…]` | `--mirror [<プロジェクト名>…]` |

付随する `--yes`・`--digest`・`--expect`・`--via`・`--reason`・`--result`・`--json` などは、内部の形のときと同じ位置と意味で読む。

見るだけの形のうち、`user` に入れずそのまま通すのは次の 3 つ: `--agree --preview [--verify] [--json]`、`--prune --preview`、
`--reviewed N --accept-unresolved --preview`（`ccnavi-review.sh decide <N> --preview` が内部で呼ぶ）。
`user handoff` と `user mirror` の見るだけの形（`--preview`）も `user` の入口の中で扱い、入口の外では断る（見るだけの形を通す `unlessPreview` は持たない）。
`user handoff`・`user mirror` を `--yes` も `--preview` も付けずに打つと、ターミナルで計画を見せて y/N を聞き、y のときだけ、見せた計画の値で書く。
`--yes --expect <値>` は y/N を省く形（ボードの経路。ターミナルでも、見せた値を渡せば使える）。`--preview` と `--yes` は同時に渡せず、`--json` は `--preview` か `--yes` と一緒に渡す。
`user prune` も、ターミナルで動かすものを見せて y/N を聞く（`--preview` は見るだけ）。

引数なしの `ccnavi user` は、入口の一覧（名前・1 行の説明・打つ例。`useronly.Listing`）を出して終わる。何も動かさない。
ユーザが打つ入口は sh にそろえる。ユーザ専用の sh は `ccnavi-user-<操作>.sh` に分かれ、確認（y/N）・`--yes`・`--preview`・usage・終了コード・一部だけ通ったときの出力は
[ユーザ専用 sh の作法](../../../.agents/docs/script-output.md)でそろえる。

| 操作 | sh | 実行ファイルの操作 |
|---|---|---|
| 承認 | `ccnavi-user-agree.sh` | `user agree`。承認のあと、`ccnavi-user-push-approved.sh` でコミットと push まで行う |
| 残った指摘の対応方針 | `ccnavi-user-decide.sh` | `user reviewed N --accept-unresolved` |
| 早めにクローズする | `ccnavi-user-close-early.sh` | `user close-early` |
| 記録の整理 | `ccnavi-user-prune.sh` | `user prune` |
| 保護対象の取り込み | `ccnavi-user-handoff.sh` | `user handoff` |
| 共通設定のミラーの同期 | `ccnavi-user-mirror.sh` | `user mirror` |
| 承認済みチケットの push | `ccnavi-user-push-approved.sh` | 無し（git だけ） |
| 子のブランチの削除 | `ccnavi-user-clean-branch.sh` | `worktree branch` |

`handoff`・`mirror`・`prune` の sh は、実行ファイルを入口の印を付けて起こすだけの薄い包み。引数はそのまま渡し、
実行ファイルは打った人の cwd のまま起こす（取り込み先のツリーと根は実行ファイルが cwd から決める）。
`ccnavi-user-lib-review.sh` は `decide` と `close-early` が呼ぶ部品で、ユーザの判断をホストに書く。単独では打たない。

#### 入口の印

`user <操作>` は、どこから呼ばれたかを示す印 `--entry <値>` を `user` の前に付けて呼ぶ。値は `sh`（`ccnavi-user-*.sh`）と
`board`（拡張のチケット管理画面の子プロセス）の 2 つ。印は `wrapperOptions` に入っていて、読み替え（`Rewrite`）と hook の正規表現は
読み飛ばす。実行ファイルは `useronly.TakeEntry` で argv から外し、引数の読みの結果（`args`）には入れない。値が 2 つのどちらでもない、
2 度ある、`user` の入口でない形は `useronly.EntryError` で断る（終了コード 2）。

印が無い `user <操作>` は、設定を読んでガードを解いた直後に、見るだけの形も含めて断る（`useronly.DirectRefusal`。終了コード 2）。
断りの文は、その操作の sh を案内する。`CCNAVI_GUARD_TICKET_APPROVAL=disable` のときは印が無くても通す。これは端末要求を切る
切り替えと同じで、テストと端末の無い実行環境のための逃げ道。印は断りの案内を出すための印で、守りではない。エージェントが打つ形は
hook が止める。

`ccnavi-review.sh decide <N> --preview`（一覧を見るだけ）は `ccnavi-review.sh` に残る。書く処理（返信・解決・マーカーを置く呼び出し）は
`ccnavi-user-*.sh` の中だけに置き、共通のファイルには読む側と、エージェントも使うホスト API の関数だけを置く。

#### 実行ファイルの読み替えと断り

`entry/cli` の `run` は引数を読む前に `useronly.Rewrite` を呼ぶ。`user <操作> …` なら、表の行に従って内部の形に書き換える。
値を取る操作（`reviewed`）で値が無い、または知らない操作のときは `useronly.EntryError` で、使い方を標準エラーに出して終了コード 2 で終わる。
`user` で始まらない引数はそのまま通る。

「`user` の入口から来た」という事実は 引数の読みの結果（`args`）に入れず、`Rewrite` が返す操作を別の変数（`entry`）で持つ。
オプションで偽装できないようにするため、`args` には何も足さない。

引数を読んだ後、`entry` が空（`user` の外）で、`useronly.Refused` が空でなければ、何も動かさず標準エラーに断りを書いて終了コード 2 で終わる。
`Refused` は `flags` の `gated` の行を、引数の読みの結果で見る（argv の文字列を探さない）。`--yes` は、どの操作にも付くので最後に見る。
`unlessPreview` の条件にヒットする形（`--agree --preview`、`--prune --preview`、`--reviewed … --preview`）は断らない。`--handoff` と `--mirror` は `--yes` の有無によらず断る。
断りの文は、対応する sh（`ccnavi-user-agree.sh` など。`Verb.Script`）と、見るだけの形があればそれを案内する。

`--version --json` は互換の版（`compat`）20 を返す。

#### hook の止め

hook の止めは表から作る。ユーザ専用の入口の止めは `DENY_TICKET_APPROVAL_CLI`（`builtin:guard-ticket-approval`）の規則にまとまる。種類は 5 つ。

| 種類 | 止める形 |
|---|---|
| `user` の入口 | 実行ファイルの呼び出しで、`wrapperOptions` を読み飛ばした後の最初の語が `user`（`useronly` の `userEntryForms`）。`--` を挟んだ形も止める。変数・glob・コマンド置換で `user` になりうる語も止める（`useronly.HiddenUserEntry`）。`prune` は別の deny（`useronly.PruneForm`）が止める。実行ファイルの呼び出しとして読む表記は、名前（`ccnavi`・`ccnavi.exe`・実行ファイルのパス・`ccnavi-launcher.sh`）と、Python から走らせる形（`python[版]`・`py` に、`-u`・`-I`・`-OO`・`-3`・`-W x`・`-X utf8` などの選択肢を挟み、`-m ccnavi`・`-mccnavi`・`-m ccnavi.__main__`・`main.py` で入る。前に `uv run`・`poetry run`・`pipenv run` を置いてもよい） |
| `ccnavi-user-*.sh` | コマンド行のどこに名前が出ても止める（`userScriptPattern`。`useronly.HumanPathForm`）。引数に依らない。表示・検索・閲覧の道具だけが並ぶ行は通す |
| 直接打つ形 | 実行ファイルのオプション（`--agree`・`--reviewed`・`--close-early` など）を `user` の外で直に打つ形 |
| 名前に依らない文字列検査 | ターミナルを求めない操作（`user agree`・`user reviewed`・`user handoff`・`user mirror` と `--yes` の組、`--choices` と `--digest` の組、`user` を伴わない単独の `--via board` / `--via=board`）と、ターミナル要求を切る形（`CCNAVI_GUARD_TICKET_APPROVAL`、`CCNAVI_` で始まる名前の途中に展開が混じる形（`env CCNAVI_GUARD_TICKET_${X}APPROVAL=disable`）、`--guard-ticket-approval`）。名前を変えたコピー・`python -c`・`awk` の `system()` でも止まる。加えて、単独の語の `user` があるコマンド行で、`--` で始まる語に展開（`$`・バッククォート）が混じれば止める（`--y${X}es`・`--y$(echo es)`。入口の表記を読めない形のため。無関係の語の展開まで止める側に広がる） |
| sh から呼ぶだけの操作 | `subs` の `ticket start/finish/…`・`review confirm/…`・`sync tidy`・`worktree retire/branch` を実行ファイルで直に打つ形 |

エージェントが sh で打てるのは `ccnavi-ticket.sh`・`ccnavi-review.sh`・`ccnavi-git.sh`（`agentScripts`）で、サブエージェントは
さらに役割の表（`useronly.subagentRoles`）で決めた操作を打てない。実行ファイルを直に呼ぶ `subs` の状態操作も、`CCNAVI_GUARD_TICKET_APPROVAL` の値によらず打てない（REQ-TKT-10）。状態を持つ `ccnavi-ticket.sh` と `ccnavi-review.sh` は、読み取りの副命令だけ打てる。`ccnavi-git.sh` は push・worktree・integrate 系だけを止め、`ccnavi-start.sh`・`ccnavi-sync.sh`・`ccnavi-worktree.sh`・`ccnavi-clean.sh` は副命令に関わらず止める。`ccnavi user --help` も `user` の入口なので止まる。

hook は擬似ターミナルを作る実行役（`script`・`tmux`・`screen`・`expect`）越しの呼び出しを読めない。
`--` で始まらない語（`$X` だけ）で `--yes` を組み立て、入口の名前も読めない形（名前を変えたコピー）は、文字列検査にヒットしない。

#### ターミナル要求の位置づけ

実行ファイルは、`ccnavi-user-agree.sh`・`ccnavi-user-decide.sh`・`ccnavi-user-close-early.sh`・`ccnavi-user-prune.sh` と、書くとき（`--preview` の無い形）の `ccnavi-user-handoff.sh` と `ccnavi-user-mirror.sh` で、標準入力がターミナルのときだけ動く。
ターミナルを求めるときに標準エラーへ出す名前は、ユーザが打つ sh の名前で、`verbs` の `terminal`（`useronly.Terminal`）が持つ。

ターミナルを求めない経路（`--yes` の承認、チケット管理画面の指摘の対応方針、チケット管理画面からの handoff の取り込みとミラーの同期）では、hook の文字列検査が唯一の防御で、ターミナル要求は 2 つ目ではない。
擬似ターミナルを使えばターミナル要求は満たせる。
