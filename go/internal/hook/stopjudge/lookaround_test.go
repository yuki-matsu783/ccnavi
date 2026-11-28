package stopjudge

import "testing"

// redirect の `<(?!<)` と heredoc の `(?P=q)`（閉じ引用符が開きと同じ）。止める形と通す形を 1 組以上持つ。
func TestRedirectsOKLookahead(t *testing.T) {
	for _, c := range []struct {
		name  string
		words []string
		ok    bool
	}{
		{"入力のリダイレクトは止める", []string{"<"}, false},
		{"入力のリダイレクト（語に続く）は止める", []string{"<file"}, false},
		{"ヒアドキュメントの << はここでは数えない", []string{"<<"}, true},
		{"ヒアドキュメントの <<EOF はここでは数えない", []string{"<<EOF"}, true},
		{"出力のリダイレクトは止める", []string{">", "out"}, false},
		{"/dev/null への出力は通す", []string{"2>/dev/null"}, true},
		{"fd の複製は通す", []string{"2>&1"}, true},
		{"&> は止める", []string{"&>", "out"}, false},
	} {
		if got := redirectsOK(c.words); got != c.ok {
			t.Errorf("%s: %v は %v のはず", c.name, c.words, c.ok)
		}
	}
}

func TestHeredocQuoteMatching(t *testing.T) {
	for _, c := range []struct {
		name, command string
		inert         bool
		head          string
		headOK        bool
	}{
		{"引用なしの区切りに展開がある", "cat <<EOF\n$x\nEOF", false, "cat <<EOF", true},
		{"引用なしの区切りに展開がない", "cat <<EOF\nabc\nEOF", true, "cat <<EOF", true},
		{"二重引用の区切りは展開されない", "cat <<\"EOF\"\n$x\nEOF", true, "cat <<\"EOF\"", true},
		{"一重引用の区切りは展開されない", "cat <<'EOF'\n$x\nEOF", true, "cat <<'EOF'", true},
		{"開きと閉じの引用が違う区切りは読まない", "cat <<\"EOF'\n$x\nEOF", true, "", false},
		{"終端の後ろに何かあれば読まない", "cat <<EOF\nabc\nEOF\nrm x", true, "", false},
		{"終端が無ければ読まない", "cat <<EOF\nabc", true, "", false},
	} {
		if got := heredocBodyInert(c.command); got != c.inert {
			t.Errorf("%s: heredocBodyInert=%v のはず（%v）", c.name, c.inert, got)
		}
		head, ok := heredocHead(c.command)
		if ok != c.headOK || head != c.head {
			t.Errorf("%s: heredocHead=(%q,%v) のはず（%q,%v）", c.name, c.head, c.headOK, head, ok)
		}
	}
}
