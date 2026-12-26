package parse

import (
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// placedBlockParser makes a block parser's nodes start, by their Pos, where
// they do in the source, behind a tab too.
type placedBlockParser struct{ parser.BlockParser }

// Open takes the line's padding (a tab partly taken by a container's marker)
// out of the block offset once the parser has read it: goldmark sets the
// node's Pos from that offset after Open, counting it in source bytes.
func (p placedBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	_, segment := reader.PeekLine()
	node, state := p.BlockParser.Open(parent, reader, pc)
	if node != nil {
		pc.SetBlockOffset(pc.BlockOffset() - segment.Padding)
	}
	return node, state
}

// newParser is goldmark's default parser with its block parsers placed.
func newParser() parser.Parser {
	blocks := parser.DefaultBlockParsers()
	for i, b := range blocks {
		blocks[i] = util.Prioritized(placedBlockParser{b.Value.(parser.BlockParser)}, b.Priority)
	}
	return parser.NewParser(
		parser.WithBlockParsers(blocks...),
		parser.WithInlineParsers(parser.DefaultInlineParsers()...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...),
	)
}
