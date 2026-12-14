#!/bin/sh
# The gate: what must pass before anything lands. factorium runs it on every
# landing (factorium.toml's [gate] fast); run it yourself before handing in.
set -eu
cd "$(dirname "$0")"
# Go's own checks: every file of the module gofmt'd (.rundays/ holds
# copies of other projects' code, which go ignores too), go vet clean.
unformatted=$(gofmt -l $(git ls-files '*.go' ':!:.rundays/**'))
if [ -n "$unformatted" ]; then
    echo "gate: gofmt -w these: $unformatted" >&2
    exit 1
fi
go vet ./...
sh -n packaging/release.sh
# Every document registered under its kind, within its budget, held to
# .docfit/baseline.json (`docfit check --help`).
docfit check
# Every promise of docs/adr/ tied to the test that keeps it
# (`truefit check --help`); 0.1.44 is the first truefit with `check`.
truefit_said=$(truefit --version 2>&1) || truefit_said="no truefit: $truefit_said"
truefit_has=$(printf '%s\n' "$truefit_said" | sed -n 's/^truefit \([0-9]*\.[0-9]*\.[0-9]*\).*/\1/p')
if [ "$(printf '%s\n' 0.1.44 "$truefit_has" | sort -t. -k1,1n -k2,2n -k3,3n | sed -n 1p)" != 0.1.44 ]; then
    echo "gate: \`truefit check\` needs truefit 0.1.44 or newer, and this is: $truefit_said. Upgrade it: brew upgrade sunfmin/tap/truefit (or brew install sunfmin/tap/truefit)." >&2
    exit 1
fi
truefit check
# The tests, run by slimfit, which holds them to .slimfit/baseline.json
# (`slimfit check --help`), in place of `go test ./...`.
slimfit check
