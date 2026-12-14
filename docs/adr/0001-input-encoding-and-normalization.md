# ADR-0001: v1 input encoding, BOM, line-ending, and size policy

- Status: Accepted
- Date: 2026-05-23
- Decider: PO (resolved in grill-0, Round 2)

## Context

Every node carries `position` (line / column / offset), so how the raw bytes become a parseable document decides the position values, their stability across platforms, the behaviour on bad bytes and the OOM surface.

## Decision

1. **Whole-document in memory.** v1 does not stream: goldmark does not, and the output is one JSON document, so streaming buys no user-visible property.

2. **No hard size cap.** No `--max-size` flag; a pathological input may OOM, acceptable for a single-shot filter, until a real report justifies a default.

3. **UTF-8 only.** UTF-16, latin-1 and other encodings are non-goals; users run such input through `iconv` first.

4. **Invalid UTF-8 is a hard error.** Exit `1` with `md2json: <path>:<line>:<col>: invalid utf-8 byte at offset <N>` on stderr, never a silent U+FFFD: a partly corrupt file must not give an AST that looks fine. Deliberately stricter than CommonMark.

5. **A leading UTF-8 BOM is stripped silently**, as static-site generators do: it is transport, not content.

6. **CRLF is normalized to LF before parsing.** Every `position` field reflects the normalized document:
   - `position.line` counts logical lines.
   - `position.column` counts UTF-8 code points within the normalized line.
   - `position.offset` is a byte offset into the normalized (LF-only, post-BOM-strip) document.

## Consequences

- **Positive.** CRLF and LF checkouts of one document give identical positions.
- **Positive.** Bad bytes never silently degrade output.
- **Positive.** No encoding, replacement or size-cap flag.
- **Negative.** A tool mapping `position.offset` back to the raw file must re-apply the BOM strip and CRLF normalization itself.
- **Negative.** Multi-hundred-MB inputs are out of scope.

## Out of scope (post-v1)

`--max-size`; encoding detection or `--encoding`; a U+FFFD-substituting mode; streaming.
