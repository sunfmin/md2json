# ADR-0004: math extension library and the dollar-sign math wire surface

- Status: Accepted
- Date: 2026-05-23
- Decider: PO (library in grill-0 Round 2; Decision 3 in the math Run's triggered grill, Round 1 A1, branch (c))

## Context

Dollar-sign math adds `inlineMath` and `math{meta: null}` to mdast node-set v1 (CONTEXT.md). goldmark ships no math extension. Surveyed: `go.abhg.dev/goldmark-mathjax` (does not exist), `github.com/litao91/goldmark-mathjax`, a hand-rolled parser, and rewriting `text` nodes in `translate` (rejected as a layering violation).

## Decision

1. **Library: `github.com/litao91/goldmark-mathjax`**, its HTML renderer unused.

2. **Wiring**: appended to `parse.New`'s extension list, ADR 0002's one-function convention. `internal/parse` registers the library's two parsers itself, its block parser wrapped against two faults that panic, lose text or misplace the block: closing a block clears the parse state of one opened on the same line, and a line's padding (a tab after `>`) is counted as source bytes. Its node records whether the fence was met.

3. **Currency rule fidelity — translate-layer demote-only post-pass.** The library matches any equal `$`-run, with no whitespace or digit checks, so `translate` re-applies the remark-math currency rule to each `*ast.InlineMath` against the source bytes and demotes a failing one to text over its whole `$...$` span, coalesced with its neighbours. It never re-promotes or rescans: no library swap, no parser fork.

4. **goldmark nodes**: `*ast.InlineMath` maps to `inlineMath{value}`, `*ast.Math` to `math{value, meta: null}`. These names stay out of CONTEXT.md, which speaks only the wire contract.

5. **Unclosed `$$` is compensated in `translate`.** The library opens a math block on any `$$`. A block is closed only by a fence in its own container: a `$$` after the blockquote or list item ended opens the next block. An unclosed block is emitted as one paragraph of one text per source line. This replaces a scan of the bytes after the body, which took that opener for the fence. An unclosed body with an internal blank line is out of scope.

6. **No runtime toggle.** Math is always on; the six v1 flags are unchanged.

## Consequences

- **Positive.** Node and field names match remark-math, so KaTeX, MathJax and remark visitors need no renaming; transport-only links no renderer, keeping the one static binary.
- **Negative.** `translate` holds two library-specific compensations (Decisions 3 and 5), deterministic and pinned by tests; a library upgrade that changes them reopens this ADR.
- **Negative.** One divergence from remark-math: when the library greedily matches across a valid inner span (`$ 5 and $x$`), the demote loses the inner match. `$5 and $x$` converges.
- **Negative.** The library is in maintenance mode; its consumed surface (two node types) is small enough to fork. It parses no fenced ` ```math `.

## Cross-references

Supersedes ADR 0002's out-of-scope line on math; its other lines stand. ADR 0001's normalization applies to math `value` bytes.
