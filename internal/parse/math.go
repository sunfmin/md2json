package parse

import (
	mathjax "github.com/litao91/goldmark-mathjax"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// mathExtender registers goldmark-mathjax's parsers, at the priorities its
// own extender gives them, with the block parser behind mathBlockParser.
// Its renderers are left out: md2json never emits HTML.
type mathExtender struct{}

func (mathExtender) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(
		parser.WithBlockParsers(util.Prioritized(mathBlockParser{mathjax.NewMathJaxBlockParser()}, 701)),
		parser.WithInlineParsers(util.Prioritized(mathjax.NewInlineMathParser(), 501)),
	)
}

// MathBlock is the library's block node, which does not say whether its
// closing fence was met, with that recorded. Pos is its opening `$$`.
type MathBlock struct {
	mathjax.MathBlock
	Closed bool
}

// mathBlockParser corrects the library's block parser where it panics, loses
// text or misplaces the block, and makes its nodes MathBlocks.
type mathBlockParser struct{ parser.BlockParser }

// Open takes the line's padding (a tab partly taken by a container's marker)
// out of the block offset once the library has read it: goldmark sets the
// node's Pos from that offset after Open, counting it in source bytes.
func (p mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	node, state := p.BlockParser.Open(parent, reader, pc)
	if node == nil {
		return nil, state
	}
	_, segment := reader.PeekLine()
	pc.SetBlockOffset(pc.BlockOffset() - segment.Padding)
	return &MathBlock{}, state
}

// Close leaves the library's state, one per document, as it is. goldmark
// opens a block on the line that ends the one before it and only then closes
// that one; the library's Close cleared the state the new block had just set.
// Nothing reads a closed block's state: a math block has no children, so one
// at a time is open, and each Open sets the state anew.
func (mathBlockParser) Close(ast.Node, text.Reader, parser.Context) {}

// Continue corrects the library's arithmetic on a line that starts with
// padding (a tab partly taken by a blockquote's marker): it counts the
// padding's columns as source bytes, in the line it keeps and in how far it
// advances the reader. The library answers Close only at the closing fence; a
// block whose container ends, or the document, is closed without it.
func (p mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	line, segment := reader.PeekLine()
	state := p.BlockParser.Continue(node, stillReader{reader}, pc)
	if state == parser.Close {
		node.(*MathBlock).Closed = true
		reader.Advance(len(line))
		return state
	}
	last := node.Lines().Len() - 1
	kept := node.Lines().At(last)
	kept.Start = max(segment.Start, kept.Start-segment.Padding)
	node.Lines().Set(last, kept)
	reader.AdvanceToEOL()
	return state
}

// stillReader is a reader that its user cannot advance.
type stillReader struct{ text.Reader }

func (stillReader) Advance(int)                   {}
func (stillReader) AdvanceAndSetPadding(int, int) {}
