#!/bin/sh
# md2json's Homebrew formula, the one place its text is written from, and the
# cut that publishes it. A release is the tag: pushing v<X.Y.Z> to origin runs
# .github/workflows/release.yml, which builds the five binaries, publishes the
# GitHub Release with SHA256SUMS, and pushes the formula this script renders
# to sunfmin/homebrew-tap (docs/adr/0003-release-pipeline.md).
#
#   release.sh formula <vX.Y.Z> <SHA256SUMS>
#                         the formula for the release, on stdout, each URL's
#                         sha256 read from the manifest; what the workflow
#                         pushes to the tap
#   release.sh dry-run [<desc>]
#                         the formula for v0.0.0 with made-up sums, on
#                         stdout, with <desc> in place of the repo's when
#                         given: what a release would refuse, it refuses
#   release.sh build <vX.Y.Z> <goos> <goarch> <out>
#                         the static binary of the release for one platform,
#                         refused when it is not of that GOARCH; what the
#                         workflow builds each of the five with
#   release.sh smoke <binary>
#                         runs the v1 ship criterion on the binary
#   release.sh prepare <vX.Y.Z>
#                         factorium.toml's cut step: the dry run, then
#                         darwin/arm64 built and smoke-tested here, as no
#                         runner of the workflow can run it; on a host that
#                         is no arm64 Mac, it says that it skipped that
#   release.sh wait <vX.Y.Z>
#                         factorium.toml's cut wait: the tag pushed to origin
#                         at HEAD, the release workflow's run which that push
#                         made waited for, never one listed before it
#                         (RELEASE_WAIT_LIMIT seconds, default 1500;
#                         RELEASE_POLL between polls, default 15), then the
#                         tap checked to carry the version. With the tag
#                         already there at HEAD, its newest run is waited
#                         for. One that fails takes away the tag it pushed;
#                         one stopped by TERM leaves it to its run
#   release.sh cut <vX.Y.Z>
#                         prepare, then wait: a cut by hand
#
# A desc is refused, naming the rule, when it is empty, longer than 80
# characters (Homebrew's cap), starts with the tool's name, says `binary` or
# `parses a command`, or ends with a period. The formula is marked
# `# audience: agent` never: the repo holds no agent skill.
set -eu
cd "$(dirname "$0")/.."

NAME=md2json
REPO=sunfmin/md2json
TAP=sunfmin/homebrew-tap
# The one sentence `brew info` shows.
DESC="Converts Markdown (CommonMark + GFM) to an mdast-style JSON tree"

usage() {
    echo "usage: release.sh formula <vX.Y.Z> <SHA256SUMS> | dry-run [<desc>] | build <vX.Y.Z> <goos> <goarch> <out> | smoke <binary> | prepare|wait|cut <vX.Y.Z>" >&2
    exit 2
}

check_tag() {
    echo "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || usage
}

# check_desc <desc>: refuses, naming the rule, a desc off the tap's standard.
check_desc() {
    refuse() {
        echo "release: desc \"$1\" $2" >&2
        exit 1
    }
    [ -n "$1" ] || refuse "$1" "is empty"
    [ "${#1}" -le 80 ] || refuse "$1" "is ${#1} characters, over Homebrew's 80"
    lower=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')
    case "$lower" in "$NAME"*) refuse "$1" "starts with the tool's name, $NAME" ;; esac
    case "$lower" in *binary*) refuse "$1" "says \`binary\`" ;; esac
    case "$lower" in *"parses a command"*) refuse "$1" "says \`parses a command\`" ;; esac
    case "$1" in *.) refuse "$1" "ends with a period" ;; esac
}

# formula <desc> <tag> <SHA256SUMS>
formula() {
    check_desc "$1"
    tag=$2
    sums=$3
    sha() {
        s=$(awk -v n="$1" '$2 == n { print $1 }' "$sums")
        [ -n "$s" ] || {
            echo "release: $sums has no sha256 for $1" >&2
            exit 1
        }
        echo "$s"
    }
    darwin_amd64=$(sha "$NAME-darwin-amd64")
    darwin_arm64=$(sha "$NAME-darwin-arm64")
    linux_amd64=$(sha "$NAME-linux-amd64")
    linux_arm64=$(sha "$NAME-linux-arm64")
    url="https://github.com/$REPO/releases/download/$tag"
    cat <<EOF
class Md2json < Formula
  desc "$1"
  homepage "https://github.com/$REPO"
  version "${tag#v}"

  on_macos do
    on_intel do
      url "$url/$NAME-darwin-amd64"
      sha256 "$darwin_amd64"
    end
    on_arm do
      url "$url/$NAME-darwin-arm64"
      sha256 "$darwin_arm64"
    end
  end

  on_linux do
    on_intel do
      url "$url/$NAME-linux-amd64"
      sha256 "$linux_amd64"
    end
    on_arm do
      url "$url/$NAME-linux-arm64"
      sha256 "$linux_arm64"
    end
  end

  def install
    binary = Dir["$NAME-*"].first
    bin.install binary => "$NAME"
  end

  test do
    assert_match "$NAME #{version}", shell_output("#{bin}/$NAME -V")
  end
end
EOF
}

dry_run() {
    sums=$(mktemp)
    trap 'rm -f "$sums"' EXIT
    for p in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64; do
        printf '%064d  %s\n' 0 "$NAME-$p" >>"$sums"
    done
    formula "$1" v0.0.0 "$sums"
}

# build <vX.Y.Z> <goos> <goarch> <out>
build() {
    CGO_ENABLED=0 GOOS=$2 GOARCH=$3 go build -trimpath \
        -ldflags="-s -w -X github.com/$REPO/internal/cli.Version=$1" -o "$4" .
    # The host's architecture says nothing of the binary's: read it back.
    go version -m "$4" | grep -qx "[[:space:]]*build[[:space:]]*GOARCH=$3" || {
        echo "release: $4 is not built for GOARCH=$3" >&2
        exit 1
    }
}

# smoke <binary>: the v1 ship criterion (CONTEXT.md) on empty input.
smoke() {
    want='{"frontmatter":null,"ast":{"type":"root","children":[]}}'
    got=$("$1" --no-position </dev/null) || got="$got (exit $?)"
    [ "$got" = "$want" ] || {
        echo "release: $1 fails the v1 ship criterion" >&2
        echo "got:  $got" >&2
        echo "want: $want" >&2
        exit 1
    }
}

prepare() {
    (dry_run "$DESC") >/dev/null
    [ "$(uname -sm)" = "Darwin arm64" ] || {
        echo "release: skipped the smoke test of darwin/arm64: this host is no arm64 Mac" >&2
        return 0
    }
    (
        tmp=$(mktemp -d)
        trap 'rm -rf "$tmp"' EXIT
        build "$1" darwin arm64 "$tmp/$NAME-darwin-arm64"
        smoke "$tmp/$NAME-darwin-arm64"
    )
    echo "release: darwin/arm64 passes the smoke test" >&2
}

# gh_wait <what> <command...>: runs the command until it prints something,
# within the wait's limit; prints it.
deadline=
gh_wait() {
    what=$1
    shift
    while :; do
        got=$("$@" 2>/dev/null || true)
        [ -z "$got" ] || {
            echo "$got"
            return 0
        }
        [ "$(date +%s)" -lt "$deadline" ] || {
            echo "release: gave up waiting for $what after ${RELEASE_WAIT_LIMIT:-1500}s" >&2
            return 1
        }
        sleep "${RELEASE_POLL:-15}"
    done
}

# newest_run <id> <none>: the newest run of $tag at $head made after run <id>,
# or <none>, a jq value, without one.
newest_run() {
    gh run list -R "$REPO" --workflow release.yml --limit 30 --json databaseId,headBranch,headSha \
        --jq "[.[] | select(.headBranch == \"$tag\" and .headSha == \"$head\" and .databaseId > $1) | .databaseId] | max // $2"
}

wait_for_release() {
    tag=$1
    version=${tag#v}
    deadline=$(($(date +%s) + ${RELEASE_WAIT_LIMIT:-1500}))
    trap 'trap - EXIT; echo "release: stopped: $tag is left as it is on origin" >&2; exit 143' TERM
    head=$(git rev-parse HEAD)
    there=$(git ls-remote origin "refs/tags/$tag^{}" "refs/tags/$tag" | awk 'NR == 1 { print $1 }')
    before=0
    if [ -z "$there" ]; then
        # An earlier cut of this commit left its run: 0 says that none did.
        before=$(gh_wait "the runs $tag already has" newest_run 0 0)
        git push -q origin "$head:refs/tags/$tag"
        trap 'echo "release: the cut failed; taking away $tag" >&2; git push -q origin ":refs/tags/$tag" || true' EXIT
    else
        peeled=$(git ls-remote origin "refs/tags/$tag^{}" | awk '{ print $1 }')
        [ "${peeled:-$there}" = "$head" ] || {
            echo "release: origin's $tag is on ${peeled:-$there}, not HEAD $head" >&2
            exit 1
        }
    fi
    run=$(gh_wait "the release run of $tag" newest_run "$before" empty)
    echo "release: waiting for https://github.com/$REPO/actions/runs/$run" >&2
    conclusion=$(gh_wait "run $run to end" \
        gh run view "$run" -R "$REPO" --json status,conclusion --jq 'select(.status == "completed") | .conclusion')
    [ "$conclusion" = success ] || {
        echo "release: run $run ended $conclusion" >&2
        exit 1
    }
    tapped=$(gh api "repos/$TAP/contents/Formula/$NAME.rb" -H 'Accept: application/vnd.github.raw')
    echo "$tapped" | grep -qx "  version \"$version\"" || {
        echo "release: run $run passed but the tap's Formula/$NAME.rb is not at $version" >&2
        exit 1
    }
    echo "$tapped" | grep -qxF "  desc \"$DESC\"" || {
        echo "release: the tap's Formula/$NAME.rb lacks desc \"$DESC\"" >&2
        exit 1
    }
    trap - EXIT
    echo "release: $tag published, the tap at $version" >&2
}

[ $# -ge 1 ] || usage
case "$1" in
formula)
    [ $# -eq 3 ] || usage
    check_tag "$2"
    formula "$DESC" "$2" "$3"
    ;;
dry-run)
    case $# in
    1) dry_run "$DESC" ;;
    2) dry_run "$2" ;;
    *) usage ;;
    esac
    ;;
build)
    [ $# -eq 5 ] || usage
    check_tag "$2"
    build "$2" "$3" "$4" "$5"
    ;;
smoke)
    [ $# -eq 2 ] || usage
    smoke "$2"
    ;;
prepare | wait | cut)
    [ $# -eq 2 ] || usage
    check_tag "$2"
    [ "$1" = wait ] || prepare "$2"
    [ "$1" = prepare ] || wait_for_release "$2"
    ;;
*) usage ;;
esac
