# ADR-0004: math extension library and the dollar-sign math wire surface

- Status: Accepted
- Date: 2026-05-23
- Decider: PO (library in grill-0 Round 2; Decision 3 in the math Run's triggered grill, Round 1 A1, branch (c))

## Context

Dollar-sign math adds `inlineMath` and `math{meta: null}` to mdast node-set v1 (CONTEXT.md). goldmark ships no math extension. Surveyed: `go.abhg.dev/goldmark-mathjax` (does not exist), `github.com/litao91/goldmark-mathjax`, a hand-rolled parser, and rewriting `text` nodes in `translate` (rejected as a layering violation).

## Decision

1. **Library: `github.com/litao91/goldmark-mathjax`**, its HTML renderer unused.

2. **Wiring**: appended to `parse.New`'s extension list, ADR 0002's one-function convention. `internal/parse` registers the library's two parsers itself, its block parser wrapped against two faults that panic or lose text: closing a block clears the parse state of one opened on the same line, and a line's padding (a tab after `>`) is counted as source bytes.

3. **Currency rule fidelity — translate-layer demote-only post-pass.** The library matches any equal `$`-run, with no whitespace or digit checks, so `translate` re-applies the remark-math currency rule to each `*ast.InlineMath` against the source bytes and demotes a failing one to text over its whole `$...$` span, coalesced with its neighbours. It never re-promotes or rescans: no library swap, no parser fork.

4. **goldmark nodes**: `*ast.InlineMath` maps to `inlineMath{value}`, `*ast.Math` to `math{value, meta: null}`. These names stay out of CONTEXT.md, which speaks only the wire contract.

5. **Unclosed `$$` is compensated in `translate`.** The library opens a math block on any `$$` and records nothing of whether it closed, so the AST cannot tell. The `translate` predicate inspects source bytes after `MathBlock.Lines().Last().Stop`, or after the opening line when the body is empty: skipping blank lines and the `>` of the block's blockquotes, a next line of two or more `$` and a whitespace tail means closed; anything else, or EOF, means unclosed, emitted as one paragraph of one text per source line. An unclosed body with an internal blank line is out of scope.

6. **No runtime toggle.** Math is always on; the six v1 flags are unchanged.

## Consequences

- **Positive.** Node and field names match remark-math, so KaTeX, MathJax and remark visitors need no renaming; transport-only links no renderer, keeping the one static binary.
- **Negative.** `translate` holds two library-specific compensations (Decisions 3 and 5), deterministic and pinned by tests; a library upgrade that changes them reopens this ADR.
- **Negative.** One divergence from remark-math: when the library greedily matches across a valid inner span (`$ 5 and $x$`), the demote loses the inner match. `$5 and $x$` converges.
- **Negative.** The library is in maintenance mode; its consumed surface (two node types) is small enough to fork. It parses no fenced ` ```math `.

## Cross-references

Supersedes ADR 0002's out-of-scope line on math; its other lines stand. ADR 0001's normalization applies to math `value` bytes.
