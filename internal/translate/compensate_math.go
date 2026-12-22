package translate

// compensate_math.go houses the two library-behavior-specific math
// compensations ADR-0004 pins (Decision 3 currency-rule demote-only post-pass
// and Decision 5 unclosed-`$$` demote), plus the cohesive group
// of ASCII byte-class helpers their predicates share.
//
// Why a separate file (same package as translate.go):
//
//   - ADR-0004's "Negative" bullets explicitly frame these as a pair ("two
//     library-behavior-specific compensations in `translate`"). The
//     file-split gives that concept a name on disk.
//   - The two compensations sit ~400 lines apart in translate.go's history
//     (currency post-pass near the top, unclosed-`$$` demote adjacent to
//     `translateMath`). Concept-locality is the win: a maintainer searching
//     "library compensation" lands in one file, not two regions.
//   - Same Go package — no public-API change, no new interface, no new seam
//     beyond the file boundary. The two entry points (`currencyPostPass`,
//     `demoteUnclosedDisplayMath`) are called from
//     `Translate` and `translateMath` respectively in translate.go.
//
// What stayed in translate.go:
//
//   - `inlineMathDelimitedSpan` — has two callers, one of which is the
//     happy-path `translateInlineMath`. The shared seam between
//     compensation and happy-path stays with the happy-path mappers.
//   - `lineEndOffset` — shared between the unclosed-`$$` demote (here) and
//     `translateThematicBreak`. The shared utility stays with its
//     mixed-caller set.

import (
	mathjax "github.com/litao91/goldmark-mathjax"
	"github.com/sunfmin/md2json/internal/parse"
	"github.com/yuin/goldmark/ast"
	textm "github.com/yuin/goldmark/text"
)

// ASCII byte-class predicates the remark-math currency-rule predicates
// inspect source bytes with.

// isASCIIWhitespace reports whether b is one of the ASCII whitespace bytes
// CommonMark treats as whitespace for the purposes of the remark-math
// currency rule predicates. Space, tab, LF, CR, FF, VT — the standard
// CommonMark whitespace set.
func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v'
}

// isASCIIDigit reports whether b is one of `0`..`9`.
func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// currencyPostPass walks the goldmark document and, for every
// `*mathjax.InlineMath` it finds, re-applies the three remark-math currency
// predicates against the original source bytes (CONTEXT.md `remark-math
// currency rule`; PRD §Implementation Decisions sub-point 2; ADR-0004
// Decision 3). On any predicate FAILURE the post-pass replaces the
// `*mathjax.InlineMath` node with an `*ast.Text` whose `Segment` covers the
// full original `$...$` range (opening `$`, interior bytes, closing `$` all
// included). The library's inline parser at
// `probe/goldmark-mathjax/inline.go:24-52` matches purely by `$`-run-length
// equality and does NOT check the predicates; translate enforces them one
// layer up.
//
// The three predicates (verbatim CONTEXT.md `remark-math currency rule`):
//   - (i)   opener-followed-by-non-whitespace: src[opener_pos+1] non-whitespace.
//   - (ii)  closer-preceded-by-non-whitespace: src[closer_pos-1] non-whitespace.
//   - (iii) closer-not-followed-by-digit: src[closer_pos+1] is EOF or non-digit.
//
// Opener / closer position derivation: the library stores the interior of
// the `$...$` match as one or more child `*ast.Text` segments on the
// InlineMath node. The `$`-run delimiters are NOT inside the children's
// segments — they were consumed by the inline parser before any child was
// appended. So we recover the delimiter positions by walking left from the
// first child's `Segment.Start` across the leading `$` run and right from
// the last child's `Segment.Stop` across the trailing `$` run. This is the
// same recovery `translateInlineMath` uses to compute the position span;
// both call sites share `inlineMathDelimitedSpan` (defined in translate.go
// alongside its happy-path caller) as the named seam.
// For the (asymmetric) trim-halfspace case (`inline.go:62-82`) where one
// side trimmed a space, the walk-leftward still lands on the opening `$`
// run because the bytes immediately before the (post-trim) first child
// are " $...". The opener_pos+1 byte is then the trimmed-away space, which
// (correctly) fails predicate (i) — exactly the divergence shape pinned by
// PRD fixture #4b.
//
// Demote-only — per ADR-0004 Decision 3, the post-pass NEVER re-promotes
// and NEVER re-scans the demoted range for an inner valid `$...$`. This is
// the load-bearing semantic difference vs. pure remark-math (which would
// recursive-rescan). Convergence and divergence traces are pinned by PRD
// fixtures #4a / #4b respectively. The library's `$$...$$` block math
// matches map to `*parse.MathBlock` and are NOT touched by this pass —
// the predicates apply to inline math only (CONTEXT.md: "Display `$$...$$`
// has no such guard").
//
// Coalescing of adjacent text siblings after demote is handled by the
// existing offset-contiguity check at `translateChildren`
// (translate.go); no new coalescing code is introduced here.
func currencyPostPass(n ast.Node, src []byte) {
	// Walk children, collecting *mathjax.InlineMath nodes to potentially
	// demote. We can't mutate-during-iterate (replacing a child mid-walk
	// shifts the sibling pointers); collect first, then act.
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		// Recurse into every node — inline math can live inside any inline
		// container (emphasis, strong, link, table cell, blockquote, list
		// item, footnote, etc.). The recursion is bounded by the AST's
		// tree shape; no cycles.
		currencyPostPass(c, src)
	}
	// Second pass: examine direct children and demote predicate-failing
	// InlineMath. Two-pass ordering guarantees we don't visit a node that
	// was replaced mid-iteration.
	var toDemote []*mathjax.InlineMath
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		im, ok := c.(*mathjax.InlineMath)
		if !ok {
			continue
		}
		if !currencyPredicatesPass(im, src) {
			toDemote = append(toDemote, im)
		}
	}
	for _, im := range toDemote {
		startOff, endOff := inlineMathDelimitedSpan(im, src)
		repl := ast.NewTextSegment(textm.NewSegment(startOff, endOff))
		n.ReplaceChild(n, im, repl)
	}
}

// currencyPredicatesPass returns true iff all three remark-math currency
// predicates pass for the given InlineMath node against the source bytes.
// A return value of false means the node should be demoted to text.
func currencyPredicatesPass(im *mathjax.InlineMath, src []byte) bool {
	startOff, endOff := inlineMathDelimitedSpan(im, src)
	// `endOff` is the offset PAST the closing `$` run, so the closer's last
	// `$` byte is at endOff-1. The "byte immediately after the closer" is
	// at endOff (or EOF).
	openerPos := startOff
	closerPos := endOff - 1
	// (i) opener followed by non-whitespace.
	if openerPos+1 >= len(src) || isASCIIWhitespace(src[openerPos+1]) {
		return false
	}
	// (ii) closer preceded by non-whitespace.
	if closerPos-1 < 0 || isASCIIWhitespace(src[closerPos-1]) {
		return false
	}
	// (iii) closer NOT followed by digit (EOF passes).
	if closerPos+1 < len(src) && isASCIIDigit(src[closerPos+1]) {
		return false
	}
	return true
}

// demoteUnclosedDisplayMath emits an unclosed `$$` block as the `paragraph`
// its lines would have been: one `text` per source line, no LF in any value,
// mirroring goldmark's prose segmentation. The first text is the opening
// line, from the `$$` (past any container prefix) to its line's end; then one
// per body line, if any. The paragraph spans them all.
//
// A body with an internal blank line is out of scope (ADR-0004 Decision 5):
// prose would split there, and this single paragraph does not.
func demoteUnclosedDisplayMath(m *parse.MathBlock, src []byte, pt *positionTracker) *Node {
	start := m.Pos()
	end := lineEndOffset(src, start)
	text := func(start, end int) *Node {
		return &Node{
			Type:         "text",
			Value:        string(src[start:end]),
			ValuePresent: true,
			Position:     pt.position(start, end),
		}
	}
	children := []*Node{text(start, end)}
	lines := m.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		end = seg.Stop
		if end > seg.Start && src[end-1] == '\n' {
			end--
		}
		children = append(children, text(seg.Start, end))
	}
	return &Node{
		Type:     "paragraph",
		Children: children,
		Position: pt.position(start, end),
	}
}
