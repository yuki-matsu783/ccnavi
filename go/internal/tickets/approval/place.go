package approval

import (
	"errors"
	"strings"

	"ccnavi/internal/infra/config"
	"ccnavi/internal/infra/fault"
	"ccnavi/internal/infra/fsio"
	"ccnavi/internal/infra/ospath"
	"ccnavi/internal/infra/tree"
	"ccnavi/internal/infra/untyped"
	"ccnavi/internal/infra/yaml"
	"ccnavi/internal/tickets/model/place"
	"ccnavi/internal/tickets/model/standing"
	"ccnavi/internal/tickets/model/ticket"
)

const (
	// FollowupKey は続きの子の目印（トップレベルの欄）。見た子の識別子の列。
	FollowupKey = "followup_of"
	// nowhereDir は親のワークツリーが決まらないときに読む、誰も作らない置き場（state の下）。
	nowhereDir = "no-parent-worktree"
	// workspaceLabel はワークスペースルートを文に出すときの名前。
	workspaceLabel = "ワークスペースルート"
)

// CopyPath は作業中の承認済みチケット（doing/）のパス。判定が読むのはここだけ。
func CopyPath(approvedDir, id string) string {
	return ospath.Join(approvedDir, string(place.Doing), id+config.MdExt)
}

// ClosedPath はクローズした承認済みチケット（done/）のパス。
func ClosedPath(approvedDir, id string) string {
	return ospath.Join(approvedDir, string(place.Done), id+config.MdExt)
}

// ParentPaths はツリーで識別子 id の親チケットがあり得るファイル（承認済みの doing/・done/、提案の todo/・review/）。
// 見る順に並ぶ。
func ParentPaths(conf *config.Settings, treeRoot, id string) []string {
	approvedDir := conf.ApprovedDir(treeRoot)
	return []string{
		CopyPath(approvedDir, id),
		ClosedPath(approvedDir, id),
		place.File(treeRoot, conf.Tickets, place.Todo, id),
		place.File(treeRoot, conf.Tickets, place.Review, id),
	}
}

// UnknownParent は子とは分かるが親を決められない（読めない・親の欄が空）ときに、親の名前の代わりに出す印。呼び手は止める側で扱う。
const UnknownParent = "?"

// TicketPaths はツリーで名前 name のチケットがあり得るファイル（承認済みの doing/・done/、提案の review/）。
// ワークツリーの役（子か親か）は、このファイルで決める。
func TicketPaths(conf *config.Settings, treeRoot, name string) []string {
	approvedDir := conf.ApprovedDir(treeRoot)
	return []string{
		CopyPath(approvedDir, name),
		ClosedPath(approvedDir, name),
		place.File(treeRoot, conf.Tickets, place.Review, name),
	}
}

// ParentOfFile はディスク上のチケットのファイル path の `parent` 欄。has は欄があるか、ok はファイルと frontmatter を
// 読めたか（読めなければ has・parent は意味を持たない。読み手は止める側で扱う）。値が空・null なら parent は空。
func ParentOfFile(path string) (parent string, has, ok bool) {
	text, err := fsio.ReadDiskText(path, fsio.Replace)
	if err != nil {
		return "", false, false
	}
	front, err := ticket.FrontMapping(text)
	if err != nil || front == nil {
		return "", false, false
	}
	return front.Text("parent"), front.Has("parent"), true
}

// ChildParent は、名前 name のワークツリーが子チケットのものなら、その親の識別子（child が真）。子でなければ child は偽。
//
// 子の承認済みチケットを置くのは、ふつう親のワークツリーなので、ワークスペースルート・プロジェクトの置き場の下・
// `.claude/worktrees/` の下のディレクトリ全部を探す（git のリポジトリかどうかは問わない）。見るファイルは TicketPaths
// （閉じた承認済みと、レビュー待ちも含む。子を閉じたあと、親が取り込んで片付けるまでの間もそのツリーは子のもの）。
// 読めないファイルと、親の欄が空のものは「子かもしれない」として child を真、親を UnknownParent にする。
func ChildParent(conf *config.Settings, root, name string) (parent string, child bool) {
	for _, top := range searchedTrees(conf, root) {
		for _, path := range TicketPaths(conf, top, name) {
			if !ospath.IsFile(path) {
				continue
			}
			found, has, ok := ParentOfFile(path)
			switch {
			case !ok || has && found == "":
				return UnknownParent, true
			case has:
				return found, true
			}
		}
	}
	return "", false
}

// searchedTrees はワークスペースルートと、プロジェクトの置き場・`.claude/worktrees/` の下のディレクトリ全部。
func searchedTrees(conf *config.Settings, root string) []string {
	tops := []string{root}
	for _, base := range []string{conf.Projects, tree.WorktreesPath(root)} {
		if base == "" {
			continue
		}
		names, err := ospath.DiskListdir(base)
		if err != nil {
			continue
		}
		for _, n := range names {
			if ospath.IsDir(ospath.Join(base, n)) {
				tops = append(tops, ospath.Join(base, n))
			}
		}
	}
	return tops
}

// FrontOf はチケットのファイルの frontmatter。無い・読めなければ nil（チケットとしての検査は掛けない）。
func FrontOf(path string) *yaml.Map {
	text, ok := fsio.ReadText(path, fsio.Strict)
	if !ok {
		return nil
	}
	front, err := ticket.FrontMapping(text)
	if err != nil {
		return nil
	}
	return front
}

// ParentIn は paths を順に見て、最初に見つかった id の親チケット（`ticket: <id>` で parent が無い）の frontmatter を
// 返す。見るのは frontmatter の ticket と parent だけで、チケットとしての検査（範囲の欄など）は掛けない。親チケットの
// 見方は shask の確認と --lint で同じにするため、ここ 1 か所で決める。見つからなければ nil。在るのに読めない
// ファイルがあれば broken が真。
func ParentIn(paths []string, id string) (front *yaml.Map, broken bool) {
	for _, path := range paths {
		if !ospath.IsFile(path) {
			continue
		}
		found := FrontOf(path)
		if found == nil {
			broken = true
			continue
		}
		if ospath.Strip(found.Text("ticket")) == id && !untyped.Present(found.Get("parent")) {
			return found, false
		}
	}
	return nil, broken
}

// reviewDir はそのツリーの提案の置き場の review/。
func reviewDir(conf *config.Settings, treeRoot string) string {
	return place.Dir(treeRoot, conf.Tickets, place.Review)
}

// Trees は承認済みチケットを持ちうるツリー全部（ワークスペース、プロジェクト、ワークツリー）。
func Trees(conf *config.Settings, root string) []tree.Tree {
	return tree.AllTrees(root, conf.Projects)
}

// ErrNoParentWorktree は親のワークツリーが無い（HEAD のブランチ名がフォルダ名と合わない・止まっている）。
// ほかのツリーのコピーで代用しないので、書く先が決まらない。理由の文は NoParentError に置く。
var ErrNoParentWorktree = errors.New("親のワークツリーが決まらない")

// NoParentError は書く先が決まらない理由を運ぶ（Error() と What は、どちらも理由の文）。errors.Is で ErrNoParentWorktree に
// 当たる。読み手に見せる文は、境界が文面ファイルの ERROR_NO_PARENT_WORKTREE から引く。
type NoParentError struct{ fault.Detail }

func (e *NoParentError) Is(target error) bool { return target == ErrNoParentWorktree }

// NewNoParentError は理由（reason）を運ぶ NoParentError を作る。
func NewNoParentError(reason string) *NoParentError {
	return &NoParentError{fault.New("ERROR_NO_PARENT_WORKTREE", fault.Values{"reason": reason}, reason)}
}

// HomeDir は、この識別子の承認済みチケットを置く置き場を返す。返すのは親のワークツリーの置き場だけ。
// 書く先も読む先も 1 つに決めるため。子のワークツリーにも checkout されるが、そこへ書くと同じ識別子が 2 通りになる。
// project はチケットのリポジトリ（ワークスペースなら空）。決まらなければ *NoParentError を返す。
func HomeDir(conf *config.Settings, root, id, parent, project string) (string, error) {
	return homeDir(conf, root, homeOf(id, parent), func(f *standing.Families, home string) standing.Standing {
		return f.Standing(home, project)
	})
}

// HomeDirRead は HomeDir の読む側。決まらなければ（フォルダが実在しても）存在しない置き場のパスを返し、読む側は
// 「何も無い」と読む。返したパスへは書かない（書くとそこに置き場ができる）。
func HomeDirRead(conf *config.Settings, root, id, parent, project string) string {
	where, err := HomeDir(conf, root, id, parent, project)
	if err != nil {
		return nowhere(conf, root, homeOf(id, parent))
	}
	return where
}

// HomeDirReadAny はリポジトリの分からないチケットの HomeDirRead。同じ名前の親のワークツリーのあるリポジトリを
// 全部探し、2 つ以上にあれば決めない。
func HomeDirReadAny(conf *config.Settings, root, id, parent string) string {
	home := homeOf(id, parent)
	where, err := homeDir(conf, root, home, func(f *standing.Families, home string) standing.Standing {
		return f.StandingAny(home)
	})
	if err != nil {
		return nowhere(conf, root, home)
	}
	return where
}

func homeOf(id, parent string) string {
	if parent != "" {
		return parent
	}
	return id
}

func homeDir(conf *config.Settings, root, home string, pick func(*standing.Families, string) standing.Standing) (string, error) {
	st := pick(standing.NewFamilies(conf, root), home)
	if st.Home == nil || st.Stop != "" {
		reason := st.Stop
		if reason == "" {
			reason = "親のワークツリー（.claude/worktrees/" + home + "）がありません"
		}
		return "", NewNoParentError(reason)
	}
	return conf.ApprovedDir(st.Home.Root), nil
}

// nowhere は親のワークツリーが決まらないときに読む、存在しない置き場のパス。ワークツリーの置き場の外の、
// state の下の決まった名前にする（誰も作らない）。
func nowhere(conf *config.Settings, root, home string) string {
	base := conf.State
	if base == "" {
		base = ospath.Join(root, config.DefaultState)
	}
	return conf.ApprovedDir(ospath.Join(base, nowhereDir, home))
}

// SourcePath は提案の、そのツリーからの相対パス（区切りは "/"）。手元と Chrome で承認済みチケットの中身を同じに
// するため絶対パスは書かない。ツリーの外（ツリーが分からない）ときだけパスのまま返す。
func SourcePath(t *ticket.Ticket) string {
	if t.TreeRoot != "" && t.Path != "" {
		rel := tree.Relative(tree.Tree{Name: t.Tree, Root: t.TreeRoot}, t.Path)
		// 相対を作れない（Windows の別のドライブ）なら Relative は絶対パスを返す。パスのまま返す。
		if rel != "" && rel != ".." && !strings.HasPrefix(rel, "../") && !ospath.IsAbs(rel) {
			return rel
		}
	}
	return t.Path
}

// treePath はツリーの名前を、ワークスペースルートからのパスに直す。ルート自身は「ワークスペースルート」。
func treePath(conf *config.Settings, root, name, project string) string {
	var found []tree.Tree
	for _, t := range Trees(conf, root) {
		if t.Name == name {
			found = append(found, t)
		}
	}
	if len(found) == 0 {
		if name == "" {
			return workspaceLabel
		}
		return name
	}
	pick := found[0]
	for _, t := range found {
		if t.Project == project {
			pick = t
			break
		}
	}
	rel, ok := ospath.Relpath(pick.Root, root)
	if !ok {
		rel = pick.Root
	}
	rel = ospath.Slashed(rel)
	if rel == "." {
		return workspaceLabel
	}
	return rel
}
