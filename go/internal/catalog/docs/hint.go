package docs

import (
	"regexp"
	"strings"

	"ccnavi/internal/catalog/docindex"
	"ccnavi/internal/infra/config"
	"ccnavi/internal/infra/fsio"
	"ccnavi/internal/infra/git"
	"ccnavi/internal/infra/hookio"
	"ccnavi/internal/infra/ospath"
	"ccnavi/internal/infra/pathcase"
	"ccnavi/internal/infra/pathmatch"
	"ccnavi/internal/infra/tree"
	"ccnavi/internal/infra/untyped"
	"ccnavi/internal/policy/texts"
	"ccnavi/internal/tickets/model/place"
)

const (
	// codeMissingFrontmatter は frontmatter の無い md を新しく作ったときの案内の理由コード。
	codeMissingFrontmatter = "NOTICE_DOC_FRONTMATTER"
	writeTool              = config.ToolWrite
	createdType            = "create"
)

// noFrontmatterNames は frontmatter を付けない決まりの md（中身がそのまま人にもモデルにも見える）。
// 決まりの文書（conventionDoc）の「付けていない」と揃える。
var noFrontmatterNames = []string{"README.md", "CLAUDE.md", "AGENTS.md", "CHANGELOG.md"}

// noFrontmatterPlaces は、決まりの文書の「対象外」の表にある置き場のうち、frontmatter を付けない・付けなくてよいもの
// （ツリーのルートからの glob。`*` は "/" もまたぐ）。表を直したら、ここも直す。テストが表と比べる。チケットと下書きの
// 置き場は設定で動くので、設定の値でも見る。
var noFrontmatterPlaces = []string{
	"wip/proposals/**",
	".ccnavi/approved/**",
	"wip/design/scripts/i*.md",
	"wip/handoff/**",
	"scratchpad/**",
	".claude/skills/yomiyasu/**",
}

// noFrontmatter は fnmatch の翻訳の和（大文字小文字を区別しない）。"/" は "/" にだけ当てる（rel は "/" 区切り）。
var noFrontmatter = func() *regexp.Regexp {
	parts := make([]string, len(noFrontmatterPlaces))
	for i, g := range noFrontmatterPlaces {
		parts[i] = pathmatch.TranslateFnmatch(g)
	}
	return regexp.MustCompile("(?i)^(?:" + strings.Join(parts, "|") + ")")
}()

// MissingFrontmatter は、Write で新しく作った md に frontmatter か type が無ければ、1 度だけ案内を返す。判定は
// 変えない。既にある md を Edit・上書きしたときは出さない。意図して frontmatter を持たない md を直すたびに促さないため。
// 対象は、書いた先のツリー（ワークスペース・プロジェクト・ワークツリー）の git で索引に入る md のうち、ccnavi
// ディレクトリの下と、決まりの文書で付けない・付けなくてよいとされる名前と置き場を除いたもの。
func MissingFrontmatter(conf *config.Settings, root string, in hookio.Input) string {
	if in.ToolName != writeTool || in.ToolResponse.String("type") != createdType {
		return ""
	}
	var raw string
	if v := in.ToolInput.Value("file_path"); untyped.Present(v) {
		raw = untyped.Text(v)
	}
	// 最後の `/` より後ろをファイル名とする。ospath.Basename は Windows でドライブ（`C:README.md`）も外すので使わない。
	name := ospath.Slashed(raw)
	name = name[strings.LastIndex(name, "/")+1:]
	if !pathcase.HasExt(raw, config.MdExt) || isNoFrontmatterName(name) {
		return ""
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd = root
	}
	// 書いた先のツリーを求め、案内の対象かを絞り込む。対象外（git の外・ccnavi 配下・付けない名前・索引が無視されている）は黙る。
	written := ospath.Abspath(ospath.Join(cwd, raw))
	where, ok := tree.TreeOf(root, fsio.FullPath(raw, cwd), conf.Projects)
	if !ok || !tree.HasGit(where.Root) {
		return ""
	}
	rel := tree.Relative(where, written)
	h := home(conf)
	var exempt []string
	for _, p := range []string{h, place.Handoff, strings.Trim(conf.Tickets, "/")} {
		if p != "" {
			exempt = append(exempt, p)
		}
	}
	if rel == "" || strings.HasPrefix(rel, "../") || docindex.Excluded(rel, exempt, keptDirs(h)) || noFrontmatter.MatchString(rel) {
		return ""
	}
	ignored, err := docindex.Ignored(where.Root, []string{rel}, git.FrontmatterHintTimeout)
	if err != nil || ignored[rel] {
		return ""
	}
	// 書いた md の頭だけを読み、frontmatter と type があるか確かめる。読めなければ案内しない（誤って促すより黙る）。
	head, ok := docindex.ReadHead(written)
	if !ok {
		return ""
	}
	front := docindex.FrontMatter(head)
	if front != nil && ospath.Strip(typeText(front.Value(fieldType))) != "" {
		return ""
	}
	shown := relTo(written, root)
	if shown == "" {
		shown = rel
	}
	return frontmatterHint(conf, root, shown, front != nil)
}

// typeText は type 欄の値を文字列にする。空とみなす値は空文字。
func typeText(v any) string {
	if !untyped.Present(v) {
		return ""
	}
	return untyped.Text(v)
}

func isNoFrontmatterName(name string) bool {
	folded := pathcase.Fold(name)
	for _, n := range noFrontmatterNames {
		if folded == pathcase.Fold(n) {
			return true
		}
	}
	return false
}

func frontmatterHint(conf *config.Settings, root, shown string, hasFront bool) string {
	values := texts.Values{"code": codeMissingFrontmatter, "shown": shown, "command": command(conf, root), "doc": conventionDoc}
	variants := texts.Variants{"what": conventionCase(root)}
	switch {
	case !hasFront:
		return texts.Say(root, "NOTICE_DOCS_FRONTMATTER__NONE", values, variants)
	case pathcase.Fold(ospath.Basename(ospath.Slashed(shown))) == pathcase.Fold(config.SkillFile):
		return texts.Say(root, "NOTICE_DOCS_FRONTMATTER__SKILL", values, variants)
	}
	return texts.Say(root, "NOTICE_DOCS_FRONTMATTER__TYPE", values, variants)
}
