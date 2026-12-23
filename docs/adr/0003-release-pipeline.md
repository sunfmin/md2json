# ADR-0003: release pipeline — toolchain, static-link strategy, checksum tool

- Status: Accepted
- Date: 2026-05-23
- Decider: PO (resolved during S13)

## Context

v1 installs two ways: `go install github.com/sunfmin/md2json@latest`, and static binaries on GitHub Releases for darwin, linux (amd64, arm64) and windows/amd64, with a checksum manifest beside them. `.github/workflows/release.yml` builds them, `release_workflow_test.go` pins its shape.

## Decision

1. **`CGO_ENABLED=0`.** Every dependency is pure Go, so the internal linker gives a static binary and cross-compiles without an Apple toolchain; no `-extldflags '-static'`.

2. **`-trimpath -ldflags="-s -w"`**: no host paths, no symbols or DWARF; errors are written by `cli`, not by Go's runtime.

3. **`-X .../cli.Version=$TAG`** stamps the release tag into `-V`; `Version` in `internal/cli/version.go` is a `var` defaulting to `dev`.

4. **`shasum -a 256`** writes `SHA256SUMS`: it exists on both Ubuntu and macOS runners, `sha256sum` only on Linux.

5. **Smoke: the v1 ship criterion on linux/amd64 in the workflow, and on darwin/arm64 on the Mac that cuts, before the tag is pushed**; off an arm64 Mac the cut says it skipped it. linux/arm64 and windows wait for a real report.

6. **Assets are named `md2json-<goos>-<goarch>[.exe]`**, `.exe` only on Windows.

7. **Runners: `ubuntu-latest` for every job.** macOS runners are scarce: a release was cancelled after 15 minutes in their queue, and point 1 needs none. Every build checks its binary's GOARCH; Go's linker signs darwin/arm64 ad hoc on any host.

8. **The Homebrew formula is rendered by `packaging/release.sh`, the one place its text, desc among it, is written from.** The workflow's `bump-homebrew` job pushes `release.sh formula <tag> SHA256SUMS` to `sunfmin/homebrew-tap`; `release.sh dry-run [<desc>]` renders it without a release.

   The script refuses a desc that is empty, over Homebrew's 80 characters, starts with the tool's name, says `binary` or `parses a command`, or ends with a period. It never marks the formula `# audience: agent`: the repo holds no agent skill.

   factorium cuts the repo (`[cut]` in `factorium.toml`): `release.sh prepare` runs point 5's smoke; `release.sh wait`, outside the heavy queue, pushes the tag, waits for the run that push made, never one listed before it, and checks the tap has the version.

## Consequences

- **Positive.** `-V`, the release name and the tag are one string, because `release.sh build` is the only thing that stamps `cli.Version`; `go install` users see `dev`.
- **Negative.** linux/arm64 and windows are never run before a user runs them; pure-Go cross-compiles and the linux/amd64 tests stand in.
- **Negative.** Two runs of one tag may differ in build ID.

## Out of scope (post-v1)

macOS notarization, Authenticode, SLSA attestation, arm64 Linux and Windows smoke tests.
