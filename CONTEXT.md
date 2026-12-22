# md2json — product glossary

_The project's words, a line or two each. The rules behind them live in the code and its tests, named beside each term; decisions in `docs/adr/`._

**Markdown (input)**:
GitHub Flavored Markdown (CommonMark plus tables, task lists, strikethrough, autolinks) with footnotes, YAML frontmatter and dollar-sign math; raw HTML is carried, not parsed into.
_Avoid_: "Markdown" unqualified. MDX, TOML frontmatter, `\(...\)` and ` ```math ` math are non-goals.

**Frontmatter**:
A YAML block fenced by `---` lines at the very top, lifted into the envelope's `frontmatter` field, never an AST node. **Unclosed-fence rule**: no closing `---`, no frontmatter; the whole input is body (`internal/parse`).
_Avoid_: meta-block, header, preamble.

**Invalid frontmatter (policy)**:
A closed fence whose YAML does not parse is a hard error at the YAML error's line, exit `1`, nothing on stdout; `--frontmatter-only` too. No soft-fallback envelope.

**AST (output) / mdast**:
The node tree under the envelope's `ast` field, shaped as remark's mdast. goldmark parses; `internal/translate` maps its AST to mdast.
_Avoid_: "goldmark AST" (an implementation detail, not the contract).

**Position info**:
`position: {start, end}`, each `{line, column, offset}`, on every node including `root` unless `--no-position`. Lines and columns are 1-indexed, columns count code points, offsets are bytes of the **normalized** document (see **Input handling**); empty input gives `root` a zero-width position.

**JSON envelope**:
Every successful run's stdout: one `{"frontmatter": <value>|null, "ast": <root>}` document, compact unless `--pretty`.

**CLI contract**:
`md2json [FILE]`: reads `FILE`, or stdin when it is absent or `-`; the envelope goes to stdout, errors to stderr. One file per run.
_Avoid_: "input mode"; say stdin or positional FILE.

**v1 flags**:
`-o/--output`, `--pretty`, `--no-position`, `--frontmatter-only`, `-h/--help`, `-V/--version`; `md2json --help` lists them (`internal/cli`).

**Exit codes**:
`0` success; `1` input that cannot be parsed (invalid UTF-8, invalid frontmatter); `2` usage error (bad flag, missing file).
_Avoid_: an error body on stdout; stdout stays clean for piping.

**Error format**:
One stderr line matching `^md2json: ([^:]+):(\d+):(\d+): (.+)$`; the path is `-` for stdin, an unknown column rounds up to `1`, and `0:0` means document-scoped (`writePositionedError` in `internal/cli/cli.go`).
_Avoid_: `stdin` or `<stdin>` as the path; `:0:` for an unknown column.

**Distribution**:
A single static Go binary on goldmark: `go install`, and the release binaries ADR 0003 builds.

**v1 ship criterion**:
`md2json < post.md` on a GFM post with frontmatter prints an envelope whose `ast` keeps to **mdast node-set v1**, exit `0`; on empty input, the exact envelopes `internal/cli/cli_test.go` pins.

**Dollar-sign math (transport-only)**:
Inline `$...$` and display `$$...$$` carried as source bytes in `inlineMath`/`math` `value`; never rendered, validated or brace-balanced (ADR 0004).
_Avoid_: "math rendering", "LaTeX support".

**remark-math currency rule**:
Inline `$...$` is math only when the opener is followed and the closer preceded by non-whitespace, and the closer is not followed by a digit; `$$` has no such guard (`currencyPredicatesPass`).
_Avoid_: "Pandoc rule", a strict `\$` opt-in.

**`inlineMath` node**:
`inlineMath{value}`: the bytes between the `$` delimiters, byte for byte.
_Avoid_: `mathInline`, one `math` node with a display flag.

**`math` node**:
`math{value, meta}`: the bytes between the `$$` fences, each line's `\n` kept; `meta` is `null` for `$$`.
_Avoid_: `blockMath`, `mathBlock`, `displayMath`.

**Unclosed-display-math fall-through rule**:
A `$$` with no closing `$$` is no math block: its lines emit as an ordinary paragraph, nothing dropped, no error (`MathBlock.Closed` in `internal/parse`, ADR 0004).
_Avoid_: a hard error, dropped bytes, a phantom closing fence.

**mdast node-set v1**:
The closed set of node types the emitter may produce, `mdastNodeSetV1` in `internal/translate/lossiness_property_test.go`; reference links, task `checked`, per-column table `align` and autolinks as `link` keep to mdast, not goldmark.
_Avoid_: "the goldmark node set".

**Text/Code value preservation**:
`value` fields carry source bytes as goldmark exposes them: `translate` does not decode, escape or trim; `code.value` keeps every line's trailing `\n` and excludes the fences.
_Avoid_: trimming or re-escaping `value` in `translate`.

**Lossiness policy (goldmark → mdast)**:
**Silent drop**: a goldmark construct outside **mdast node-set v1** is dropped, with no log, no `html` dump and no `unknown` node.
_Avoid_: "graceful degradation", an `unknown` node.

**Input handling**:
The whole document is read into memory, UTF-8 only; invalid UTF-8 is a hard error, a leading BOM is stripped and CRLF and CR become LF before parsing (`internal/read`).
_Avoid_: lenient or auto-detected encoding, U+FFFD replacement.

**Wedge (why this exists)**:
mdast-shaped JSON for GFM with frontmatter from one static Go binary, with no Node, Python or Haskell runtime, unlike `pandoc -t json`, `remark-parse` and `marked`.
