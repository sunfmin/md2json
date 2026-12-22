package parse

import (
	"errors"
	"slices"
	"testing"

	mathjax "github.com/litao91/goldmark-mathjax"
	"github.com/yuin/goldmark/ast"
)

// TestParseClosedFenceMapFrontmatter pins the happy path: a closed YAML
// fence at the top with a map body lifts a map value to Result.Frontmatter.
// Acceptance criterion #1 for S09.
func TestParseClosedFenceMapFrontmatter(t *testing.T) {
	src := []byte("---\ntitle: x\n---\n\nbody\n")
	r, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	m, ok := r.Frontmatter.(map[string]any)
	if !ok {
		t.Fatalf("Frontmatter type: got %T, want map[string]any", r.Frontmatter)
	}
	if m["title"] != "x" {
		t.Errorf("Frontmatter[title]: got %v, want %q", m["title"], "x")
	}
	if r.Doc == nil {
		t.Fatal("Doc should not be nil")
	}
	// Body should have at least one child (a paragraph). The exact shape is
	// owned by translate; here we only assert the body was parsed.
	if r.Doc.ChildCount() == 0 {
		t.Errorf("Doc should have body children; got 0")
	}
}

// TestParseDuplicateKeyYAMLTypeErrorFlattens pins that the yaml.v3
// TypeError flavor (duplicate-key, type-mismatch, etc.) is flattened into
// a single-line `cleanMsg` so the canonical stderr regex (one line per
// diagnostic) still matches. The duplicate-key entry's YAML-region line
// number translates to source coordinates.
func TestParseDuplicateKeyYAMLTypeErrorFlattens(t *testing.T) {
	src := []byte("---\ntitle: x\ntitle: y\n---\n")
	_, err := Parse(src)
	if err == nil {
		t.Fatal("Parse: got nil error, want *InvalidFrontmatterError")
	}
	var ife *InvalidFrontmatterError
	if !errors.As(err, &ife) {
		t.Fatalf("Parse error type: got %T (%v), want *InvalidFrontmatterError", err, err)
	}
	// "title: y" is at yaml-region line 2 (source line 3).
	if ife.Line != 3 {
		t.Errorf("Line: got %d, want 3", ife.Line)
	}
	// Most important: no embedded newline.
	for _, c := range ife.Msg {
		if c == '\n' {
			t.Errorf("Msg contains '\\n', breaks the one-line canonical stderr regex: %q", ife.Msg)
			break
		}
	}
	// Sanity check on content; we don't pin the exact yaml.v3 wording but
	// the cleaned msg should mention the duplicate key.
	if !contains(ife.Msg, "title") || !contains(ife.Msg, "already defined") {
		t.Errorf("Msg: got %q, want it to mention the duplicate key (\"title\" + \"already defined\")", ife.Msg)
	}
}

// contains is a small helper to avoid pulling in strings just for the
// single Contains call in the test above; keeping the test file's imports
// scoped to the standard testing + errors packages this slice introduced.
func contains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// TestParseRegistersMathExtension is the S01 tracer bullet: the math
// extension MUST be registered in `parse.New`'s standard extension set
// (no flag, no opt-in). The observable wire-side proof is that parsing
// `$x$` produces a goldmark node of kind "InlineMath" somewhere in the
// resulting tree — without the extension, the input parses as a plain
// `text` containing the literal `$x$` byte run.
//
// The kind name "InlineMath" is the public goldmark-ast NodeKind
// registered by `github.com/litao91/goldmark-mathjax` (see ADR-0004
// Decision 4 and probe/goldmark-mathjax/block_inline.go:28). Asserting
// on the kind name (a string) rather than importing the library type
// keeps this test resilient to library struct-name churn while still
// pinning the load-bearing contract: the math extension IS wired into
// the standard extension set.
//
// S02 (inline-math happy path) is what surfaces the math node onto the
// JSON wire as `inlineMath{value}`; this S01 test only asserts the
// extension is loaded — the translate-layer mapping is intentionally
// not in scope for S01.
func TestParseRegistersMathExtension(t *testing.T) {
	src := []byte("$x$")
	r, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if r.Doc == nil {
		t.Fatal("Doc should not be nil")
	}
	if !containsNodeKind(r.Doc, "InlineMath") {
		t.Errorf("Parse(%q): no goldmark node of kind %q found in the AST; the math extension is not wired into parse.New (S01 acceptance criterion #2)", src, "InlineMath")
	}
}

// containsNodeKind walks the goldmark AST rooted at n and returns true
// iff any descendant (or n itself) has a `Kind().String()` equal to
// `kind`. Used by TestParseRegistersMathExtension to assert math-node
// presence without importing the goldmark-mathjax library directly
// (the extension's NodeKind names are part of the library's public
// contract per probe/goldmark-mathjax/block_inline.go:28 +
// block_node.go:9).
func containsNodeKind(n ast.Node, kind string) bool {
	if n == nil {
		return false
	}
	if n.Kind().String() == kind {
		return true
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if containsNodeKind(c, kind) {
			return true
		}
	}
	return false
}

// findMathBlock walks the goldmark AST rooted at n and returns the first
// `*mathjax.MathBlock` it finds (depth-first preorder). Returns nil if none.
// Used by TestParseUnclosedAndClosedDisplayMathHaveIdenticalLinesLastStop to
// reach into the library's block node from the parse-layer test scope.
func findMathBlock(n ast.Node) *mathjax.MathBlock {
	if n == nil {
		return nil
	}
	if mb, ok := n.(*mathjax.MathBlock); ok {
		return mb
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if mb := findMathBlock(c); mb != nil {
			return mb
		}
	}
	return nil
}

// TestParseUnclosedAndClosedDisplayMathHaveIdenticalLinesLastStop is S05's
// PRD fixture #14 (library-contract A-vs-B equivalence). It pins the
// load-bearing library-behavior invariant that ADR-0004 Decision 5's
// unclosed-`$$` translate compensation rests on:
//
//	The AST alone cannot distinguish a closed `$$...$$` block from one
//	whose closing fence was never written. Both produce a `*mathjax.MathBlock`
//	whose `Lines().Last().Stop` lands at the byte offset immediately AFTER
//	the body line's terminating LF — identical for input `$$\nx\n` (5 bytes,
//	no closer, EOF after body LF) and `$$\nx\n$$\n` (8 bytes, closed). The
//	closing-fence line is NOT appended to `Lines()` per
//	`probe/goldmark-mathjax/block.go:49-57`, which returns parser.Close
//	BEFORE the body-line append branch at `block.go:60-64`. The closed-vs-
//	unclosed decision the translate post-pass makes therefore MUST inspect
//	source bytes AFTER `Lines().Last().Stop`, not any field on MathBlock
//	itself (MathBlock embeds `ast.BaseBlock` and adds zero fields per
//	`probe/goldmark-mathjax/block_node.go:5-7`).
//
// This is behavioral, not structural — a future library upgrade may add
// fields to MathBlock without breaking this test, as long as the
// Lines().Last().Stop equality on A and B holds. The test will fail
// explicitly (and trigger an ADR-0004 reopen) if a future upgrade either
// switches A to decline-to-match or appends the closing fence to B's
// Lines() (making A's and B's Stop differ).
//
// Cross-ref PRD Testing Decisions §fixture #14 + ADR-0004 Decision 5 +
// CONTEXT.md `Unclosed-display-math fall-through rule`.
func TestParseUnclosedAndClosedDisplayMathHaveIdenticalLinesLastStop(t *testing.T) {
	srcA := []byte("$$\nx\n")     // 5 bytes, unclosed, EOF after body LF
	srcB := []byte("$$\nx\n$$\n") // 8 bytes, closed

	rA, err := Parse(srcA)
	if err != nil {
		t.Fatalf("Parse A: %v", err)
	}
	rB, err := Parse(srcB)
	if err != nil {
		t.Fatalf("Parse B: %v", err)
	}

	mbA := findMathBlock(rA.Doc)
	if mbA == nil {
		t.Fatalf("input A %q: no *mathjax.MathBlock in AST; library declined to match the opening `$$`, which would break ADR-0004 Decision 5's premise (the compensation assumes the library always emits a MathBlock for `$$`-opened blocks regardless of closer)", srcA)
	}
	mbB := findMathBlock(rB.Doc)
	if mbB == nil {
		t.Fatalf("input B %q: no *mathjax.MathBlock in AST; library failed on the closed case, which would break the S03 happy path too", srcB)
	}

	linesA := mbA.Lines()
	if linesA == nil || linesA.Len() == 0 {
		t.Fatalf("A: MathBlock.Lines() is empty; ADR-0004 Decision 5's predicate has no Last().Stop to inspect")
	}
	linesB := mbB.Lines()
	if linesB == nil || linesB.Len() == 0 {
		t.Fatalf("B: MathBlock.Lines() is empty")
	}

	stopA := linesA.At(linesA.Len() - 1).Stop
	stopB := linesB.At(linesB.Len() - 1).Stop

	const wantStop = 5 // orig pos 5 in both A and B (offset past body's terminating LF)
	if stopA != wantStop {
		t.Errorf("A: Lines().Last().Stop = %d, want %d (offset past body line's terminating LF)", stopA, wantStop)
	}
	if stopB != wantStop {
		t.Errorf("B: Lines().Last().Stop = %d, want %d (offset past body line's terminating LF; closing-fence line is NOT appended to Lines() per probe/goldmark-mathjax/block.go:49-57)", stopB, wantStop)
	}
	if stopA != stopB {
		t.Errorf("A and B have different Lines().Last().Stop (A=%d, B=%d) — ADR-0004 Decision 5's premise (closed vs unclosed indistinguishable from AST alone) is broken; reopen ADR-0004", stopA, stopB)
	}
}

// An unclosed `---` fence is body-only: no frontmatter, and the `---` line
// parses as a thematic break among the body's children, whether or not the
// lines after it would parse as YAML.
func TestParseUnclosedFenceTreatsAllAsBody(t *testing.T) {
	for _, src := range []string{"---\ntitle: x\n", "---\ntitle x y\n", "---"} {
		t.Run(src, func(t *testing.T) {
			r, err := Parse([]byte(src))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if r.Frontmatter != nil {
				t.Errorf("Frontmatter: got %v, want nil (unclosed fence is body-only)", r.Frontmatter)
			}
			if r.Doc == nil {
				t.Fatal("Doc should not be nil")
			}
			if r.Doc.ChildCount() == 0 {
				t.Errorf("Doc should have body children (the `---` line is a thematic break); got 0")
			}
		})
	}
}

// A `---` below line 1 opens no frontmatter: it is a thematic break and what
// follows it stays body, whether or not that would parse as YAML.
func TestParseFenceOnLineTwoIsBody(t *testing.T) {
	brk, para := ast.KindThematicBreak, ast.KindParagraph
	cases := []struct {
		src  string
		want []ast.NodeKind
	}{
		{"# T\n---\nhello\n", []ast.NodeKind{ast.KindHeading, brk, para}},
		{"\n---\nhello\n", []ast.NodeKind{brk, para}},
		{"# T\n---\na: b: c\n", []ast.NodeKind{ast.KindHeading, brk, para}},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			r, err := Parse([]byte(c.src))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if r.Frontmatter != nil {
				t.Errorf("Frontmatter: got %v, want nil", r.Frontmatter)
			}
			var got []ast.NodeKind
			for n := r.Doc.FirstChild(); n != nil; n = n.NextSibling() {
				got = append(got, n.Kind())
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("Doc's children: got %v, want %v", got, c.want)
			}
		})
	}
}

// A closed fence holding a YAML scalar lifts the scalar itself, typed:
// a string, an int, or nil for `null`.
func TestParseClosedFenceScalarFrontmatter(t *testing.T) {
	cases := []struct {
		name, src string
		want      any
	}{
		{"string", "---\n\"hello\"\n---\n", "hello"},
		{"number", "---\n42\n---\n", 42},
		{"null", "---\nnull\n---\n", nil},
		// The closing fence is the source's last line, with no newline.
		{"fence at EOF", "---\n42\n---", 42},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := Parse([]byte(c.src))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if r.Frontmatter != c.want {
				t.Errorf("Frontmatter: got %v (%T), want %v (%T)", r.Frontmatter, r.Frontmatter, c.want, c.want)
			}
		})
	}
}

// TestParseBacktickAfterTabInBlockquote holds a document that goldmark
// v1.8.2's fenced-code parser panicked on: the quote's tab leaves the run of
// backticks behind an indent, and it is too short to open a fence.
func TestParseBacktickAfterTabInBlockquote(t *testing.T) {
	src := []byte("> \t`")
	r, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	quote, ok := r.Doc.FirstChild().(*ast.Blockquote)
	if !ok {
		t.Fatalf("first child: got %T, want *ast.Blockquote", r.Doc.FirstChild())
	}
	para, ok := quote.FirstChild().(*ast.Paragraph)
	if !ok {
		t.Fatalf("quote's child: got %T, want *ast.Paragraph", quote.FirstChild())
	}
	if got := string(para.Lines().Value(src)); got != "`" {
		t.Errorf("paragraph: got %q, want %q", got, "`")
	}
}

// TestParseMathBlockOpenedBeforePreviousCloses holds a document that
// goldmark-mathjax panicked on: the `$$` line outside the list item opens a
// block while the item's is still open, so the first's Close comes between
// the second's Open and its Continue.
func TestParseMathBlockOpenedBeforePreviousCloses(t *testing.T) {
	src := []byte("1. $$x\n$$a\nb")
	r, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	list := r.Doc.FirstChild()
	if _, ok := list.FirstChild().FirstChild().(*mathjax.MathBlock); !ok {
		t.Errorf("list item's child: got %T, want *mathjax.MathBlock", list.FirstChild().FirstChild())
	}
	second, ok := list.NextSibling().(*mathjax.MathBlock)
	if !ok {
		t.Fatalf("after the list: got %T, want *mathjax.MathBlock", list.NextSibling())
	}
	if got := string(second.Lines().Value(src)); got != "b" {
		t.Errorf("second block's lines: got %q, want %q", got, "b")
	}
}

// TestParseMathBlockLinesAfterTabInBlockquote holds math blocks whose lines
// start with a quote's tab, which goldmark hands on as padding. The library
// counts padding as source bytes: it panicked, lost text, or opened a second
// block at the closing fence.
func TestParseMathBlockLinesAfterTabInBlockquote(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{">  $$\n> \t", ""},
		{">   $$\n>\t\n", "\n"},
		{">\t$$\n>\tx\n>\t$$\n", "x\n"},
		{"> $$\n>\tx\n> $$\n", "x\n"},
	} {
		r, err := Parse([]byte(tc.src))
		if err != nil {
			t.Fatalf("%q: Parse: %v", tc.src, err)
		}
		quote := r.Doc.FirstChild()
		math, ok := quote.FirstChild().(*mathjax.MathBlock)
		if !ok || quote.ChildCount() != 1 {
			t.Errorf("%q: quote holds %d children, first %T; want one *mathjax.MathBlock", tc.src, quote.ChildCount(), quote.FirstChild())
			continue
		}
		got := ""
		for i := 0; i < math.Lines().Len(); i++ {
			seg := math.Lines().At(i)
			if seg.Start > seg.Stop {
				t.Errorf("%q: line %d is [%d, %d)", tc.src, i, seg.Start, seg.Stop)
				continue
			}
			got += tc.src[seg.Start:seg.Stop]
		}
		if got != tc.want {
			t.Errorf("%q: lines %q, want %q", tc.src, got, tc.want)
		}
	}
}
