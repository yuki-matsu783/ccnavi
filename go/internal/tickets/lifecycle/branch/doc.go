// Package branch は、ブランチ・ワークツリーの名前とチケットの結び付きを読む。読むだけで、何も書かず、ネットワークにも
// 出ない。ホストの応答は sh が取ってきたまま渡し、ここが読む（どの MR が関係するか・フォークか・マージ済みか）。
//
//   - 依頼文にある issue・MR の指定（`#152`・`issue 152`・`.../issues/152`・`!5`・`MR 5`・`.../pull/5` など）を見つけ、
//     着手の前に紐づくブランチを確かめる指示を足す（PromptRefs・PromptContext。UserPromptSubmit の hook）。
//   - `ccnavi branches <issue|mr> <番号> [checked|unchecked|failed ...] --result <応答>`: 手元の候補（名前に番号を含む
//     ブランチ・ワークツリー、issue: か mr: があるチケット）を集め、sh が取ってきたホストの応答と合わせて出す（Report・Source）。
//   - 直接作業の取り込み先のブランチが、チケットに結び付くかを答える（BaseBound。ccnavi-worktree.sh の本体 cut が使う）。
//   - `ccnavi ticket next-id`: 直接作業のワークツリー名に付ける次の通し番号を答える（RunNextID・SerialNames）。
//
// 置き場を探すツリーの根と名前の照合は integrate の TreeRoots・NamedFile を使う。依頼文の式は RE2 で読み、前後の字の条件は
// infra/lookaround で当たりの前後を見る。
package branch
