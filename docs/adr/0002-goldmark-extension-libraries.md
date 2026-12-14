# ADR-0002: goldmark extension libraries and the YAML-only frontmatter pin

- Status: Accepted
- Date: 2026-05-23
- Decider: PO (resolved in TDD-stage S03)

## Context

The parser is `github.com/yuin/goldmark`, and v1 parses GFM, footnotes and YAML frontmatter, with TOML frontmatter a non-goal. goldmark ships GFM and footnotes as standard extensions; frontmatter needs a third-party library or a hand-rolled detector.

## Decision

1. **GFM**: `extension.GFM` (Table, Strikethrough, Linkify, TaskList), from goldmark's own module: no extra dependency, no version skew.

2. **Footnotes**: `extension.Footnote`, same module, same reason.

3. **YAML frontmatter**: `go.abhg.dev/goldmark/frontmatter` with `Formats: []frontmatter.Format{frontmatter.YAML}`. TOML is never registered, so a document starting with `+++` is parsed as body content, with no runtime check in `parse`.

4. **YAML library**: `gopkg.in/yaml.v3`, pulled by the frontmatter library; a `parse`-internal detail, replaceable without touching another module.

5. **Integration mode**: `Mode: 0`. `parse.Parse` decodes `frontmatter.Get(ctx)` into `any` itself, so YAML scalars and maps both flow through and `parse`, not goldmark's metadata cache, owns the envelope's frontmatter shape.

## Consequences

- **Positive.** Upgrading goldmark upgrades GFM and footnotes with it.
- **Positive.** TOML is excluded by construction, not by a branch.
- **Negative.** The frontmatter library links `github.com/BurntSushi/toml` though md2json never calls it: a few hundred KB of binary.
- **Negative.** The enabled set is one function, `parse.New`, by convention: a new extension must be threaded through it.

## Out of scope (post-v1)

A runtime `--extensions` flag (the enabled set is the wire contract), MDX, TOML frontmatter, streaming (ADR 0001). Math was here until ADR 0004.
