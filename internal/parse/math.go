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

// mathBlockParser gives each open math block its own copy of the library's
// parse state. The library keeps one state per document, under a single
// context key; goldmark opens a block on the line that ends the one before
// it, and closes that one after, which cleared the new block's state and
// made its Continue panic.
type mathBlockParser struct{ parser.BlockParser }

// mathStatesKey holds the document's map[ast.Node]*mathBlockContext.
var mathStatesKey = parser.NewContextKey()

func (p mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	own := &mathBlockContext{Context: pc}
	node, state := p.BlockParser.Open(parent, reader, own)
	if node != nil {
		states := pc.ComputeIfAbsent(mathStatesKey, func() any {
			return map[ast.Node]*mathBlockContext{}
		}).(map[ast.Node]*mathBlockContext)
		states[node] = own
	}
	return node, state
}

func (p mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	return p.BlockParser.Continue(node, reader, mathState(node, pc))
}

func (p mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {
	p.BlockParser.Close(node, reader, mathState(node, pc))
}

func mathState(node ast.Node, pc parser.Context) *mathBlockContext {
	return pc.Get(mathStatesKey).(map[ast.Node]*mathBlockContext)[node]
}

// mathBlockContext is the document's context with one math block's state in
// place of the shared one. The library's block parser sets a single key.
type mathBlockContext struct {
	parser.Context
	state any
}

func (c *mathBlockContext) Get(parser.ContextKey) any          { return c.state }
func (c *mathBlockContext) Set(_ parser.ContextKey, value any) { c.state = value }
