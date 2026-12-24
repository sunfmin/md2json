package main_test

// Tests of packaging/release.sh, the one place the Homebrew formula's text is
// written from: its dry run renders the formula with the repo's desc, or with
// the desc it is given, and refuses a desc that breaks the tap's standard. Its
// build runs for real; its cut runs in a tree of its own, where it pushes a tag,
// on a go that hands it a binary made beforehand.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The desc the formula carries; the script holds it, this pins it.
const formulaDesc = "Converts Markdown (CommonMark + GFM) to an mdast-style JSON tree"

func dryRun(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := exec.Command("packaging/release.sh", append([]string{"dry-run"}, args...)...)
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return out.String(), errb.String(), err
}

func TestReleaseDryRunRendersFormulaWithDesc(t *testing.T) {
	out, stderr, err := dryRun(t)
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, stderr)
	}
	if !strings.Contains(out, `desc "`+formulaDesc+`"`) {
		t.Errorf("formula lacks desc %q:\n%s", formulaDesc, out)
	}
	if !strings.Contains(out, "class Md2json < Formula") {
		t.Errorf("formula lacks its class line:\n%s", out)
	}
	// md2json holds no agent skill: its formula is never marked for agents.
	if strings.Contains(out, "# audience: agent") {
		t.Errorf("formula carries `# audience: agent`:\n%s", out)
	}
}

func TestReleaseDryRunRefusesBadDesc(t *testing.T) {
	long := strings.Repeat("x", 81)
	for _, c := range []struct{ desc, rule string }{
		{"", "empty"},
		{long, "80"},
		{"md2json converts Markdown", "name"},
		{"Converts a binary tree", "binary"},
		{"Converts Markdown, parses a command line", "parses a command"},
		{"Converts Markdown to JSON.", "period"},
	} {
		_, stderr, err := dryRun(t, c.desc)
		if err == nil {
			t.Errorf("dry run passed desc %q", c.desc)
			continue
		}
		if !strings.Contains(stderr, c.rule) {
			t.Errorf("refusal of %q does not name rule %q: %s", c.desc, c.rule, stderr)
		}
	}
}

// releaseTree is a repo of its own holding packaging/release.sh, its origin a
// bare repo beside it. GitHub is stood in for by tests/standins/gh, its state
// in gh/, and go by goThatBuilds: TestReleaseBuild runs the real one.
type releaseTree struct {
	dir, gh string
	env     []string
}

// goThatBuilds is a go whose every build is a darwin/arm64 program that
// prints envelope: a cut takes from go only the binary and its GOARCH.
func goThatBuilds(envelope string) string {
	return `#!/bin/sh
case "$1" in
build)
	while [ "$1" != -o ]; do shift; done
	cat >"$2" <<'EOF'
#!/bin/sh
printf '%s' '` + envelope + `'
EOF
	chmod +x "$2"
	;;
version) printf '\tbuild\tGOARCH=arm64\n' ;;
esac
`
}

func newReleaseTree(t *testing.T, envelope string) releaseTree {
	t.Helper()
	root := t.TempDir()
	r := releaseTree{dir: filepath.Join(root, "repo"), gh: filepath.Join(root, "gh")}
	standins, err := filepath.Abs("tests/standins")
	if err != nil {
		t.Fatal(err)
	}
	r.env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+standins+":"+os.Getenv("PATH"), "GH_STATE="+r.gh,
		"RELEASE_POLL=0", "RELEASE_WAIT_LIMIT=60", "GIT_CONFIG_GLOBAL=/dev/null")
	script, err := os.ReadFile("packaging/release.sh")
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		"repo/packaging/release.sh": string(script),
		"bin/go":                    goThatBuilds(envelope),
		"gh/formula.rb":             "  version \"0.2.6\"\n  desc \"" + formulaDesc + "\"\n",
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.git(t, "init", "-q", "--bare", "../origin")
	r.git(t, "init", "-q")
	r.git(t, "remote", "add", "origin", "../origin")
	r.git(t, "add", ".")
	r.git(t, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "release")
	return r
}

func (r releaseTree) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// lists sets what each call of `gh run list` answers: runs of v0.2.6 at HEAD,
// each "<id> <status> <conclusion>".
func (r releaseTree) lists(t *testing.T, calls ...[]string) {
	t.Helper()
	head := r.git(t, "rev-parse", "HEAD")
	for i, runs := range calls {
		var listed []string
		for _, run := range runs {
			f := strings.Split(run, " ")
			listed = append(listed, fmt.Sprintf(`{"databaseId":%s,"headBranch":"v0.2.6","headSha":%q,"status":%q,"conclusion":%q}`, f[0], head, f[1], f[2]))
		}
		file := filepath.Join(r.gh, fmt.Sprintf("runs.%d.json", i+1))
		if err := os.WriteFile(file, []byte("["+strings.Join(listed, ",")+"]"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (r releaseTree) command(verb string, env ...string) (*exec.Cmd, *strings.Builder) {
	cmd := exec.Command("packaging/release.sh", verb, "v0.2.6")
	cmd.Dir, cmd.Env = r.dir, append(r.env, env...)
	said := &strings.Builder{}
	cmd.Stdout, cmd.Stderr = said, said
	return cmd, said
}

func (r releaseTree) tagged(t *testing.T) bool {
	t.Helper()
	return r.git(t, "ls-remote", "origin", "refs/tags/v0.2.6") != ""
}

func TestCutWaitsForTheRunItsPushMade(t *testing.T) {
	const old = "100 completed failure"
	r := newReleaseTree(t, v1ShipCriterionEnvelope)
	// Before the push, twice while the new run is not listed yet, then both.
	r.lists(t, []string{old}, []string{old}, []string{old}, []string{"200 completed success", old})
	cmd, said := r.command("cut")
	if err := cmd.Run(); err != nil {
		t.Fatalf("the cut failed: %v\n%s", err, said)
	}
	if !strings.Contains(said.String(), "/actions/runs/200") {
		t.Errorf("the cut did not wait for run 200:\n%s", said)
	}
	if !r.tagged(t) {
		t.Errorf("the cut passed and left no tag:\n%s", said)
	}
}

func TestCutNeverTakesAnOlderRunForItsOwn(t *testing.T) {
	r := newReleaseTree(t, v1ShipCriterionEnvelope)
	r.lists(t, []string{"100 completed success"})
	cmd, said := r.command("wait", "RELEASE_WAIT_LIMIT=0")
	if err := cmd.Run(); err == nil || !strings.Contains(said.String(), "gave up waiting for the release run") {
		t.Errorf("with no run of its own the cut ended %v:\n%s", err, said)
	}
	if r.tagged(t) {
		t.Errorf("the failed cut left its tag:\n%s", said)
	}
}

func TestCutPushesNoTagWhileTheRunsCannotBeRead(t *testing.T) {
	r := newReleaseTree(t, v1ShipCriterionEnvelope)
	cmd, said := r.command("wait", "RELEASE_WAIT_LIMIT=0", "GH_FAULT=not-found")
	if err := cmd.Run(); err == nil || strings.Contains(said.String(), "taking away") || r.tagged(t) {
		t.Errorf("the cut ended %v, after a tag it could tell no run of:\n%s", err, said)
	}
}

func TestCutTakesTheRunOfATagAlreadyThere(t *testing.T) {
	r := newReleaseTree(t, v1ShipCriterionEnvelope)
	r.git(t, "push", "-q", "origin", "HEAD:refs/tags/v0.2.6")
	r.lists(t, []string{"100 completed success"})
	cmd, said := r.command("wait")
	if err := cmd.Run(); err != nil {
		t.Errorf("the cut failed: %v\n%s", err, said)
	}
}

// A stopped wait leaves its tag to the run the push started: factorium finds
// the version by it.
func TestStoppedWaitLeavesItsTag(t *testing.T) {
	r := newReleaseTree(t, v1ShipCriterionEnvelope)
	r.lists(t, nil, []string{"200 in_progress "})
	cmd, said := r.command("wait", "RELEASE_POLL=30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// The second listing comes after the push.
	deadline := time.Now().Add(30 * time.Second)
	for listed := ""; listed != "2\n"; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the wait never asked for its run:\n%s", said)
		}
		b, _ := os.ReadFile(filepath.Join(r.gh, "listed"))
		listed = string(b)
	}
	// The whole group at once, as factorium ends a command.
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Errorf("the stopped wait passed:\n%s", said)
	}
	if !r.tagged(t) {
		t.Errorf("the stopped wait took its tag away from its run:\n%s", said)
	}
}

func TestCutSmokeTestsBeforeTheTag(t *testing.T) {
	r := newReleaseTree(t, "not the envelope")
	r.lists(t, nil, []string{"200 completed success"})
	if runtime.GOOS+"/"+runtime.GOARCH == "darwin/arm64" {
		cmd, said := r.command("cut")
		if err := cmd.Run(); err == nil || !strings.Contains(said.String(), "not the envelope") {
			t.Errorf("the smoke test let a broken binary by: %v\n%s", err, said)
		}
		if r.tagged(t) || strings.Contains(said.String(), "taking away") {
			t.Errorf("a tag was pushed before the smoke test:\n%s", said)
		}
	}
	// A host that cannot run the binary says so, and goes on.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "uname"), []byte("#!/bin/sh\necho Linux x86_64\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd, said := r.command("prepare", "PATH="+bin+":"+os.Getenv("PATH"))
	if err := cmd.Run(); err != nil || !strings.Contains(said.String(), "skipped") {
		t.Errorf("off an arm64 Mac, prepare ended %v without saying what it skipped:\n%s", err, said)
	}
}

// The one build of a release binary: static, no host paths, the tag stamped
// into -V, for the platform asked for, and it passes the smoke test.
func TestReleaseBuild(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "md2json")
	if out, err := exec.Command("packaging/release.sh", "build", "v1.2.3", runtime.GOOS, runtime.GOARCH, bin).CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	if out, err := exec.Command(bin, "-V").CombinedOutput(); err != nil || string(out) != "md2json v1.2.3\n" {
		t.Errorf("-V of the build for v1.2.3: %v, %q", err, out)
	}
	if out, err := exec.Command("packaging/release.sh", "smoke", bin).CombinedOutput(); err != nil {
		t.Errorf("the build fails the smoke test: %v\n%s", err, out)
	}
	meta, err := exec.Command("go", "version", "-m", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("go version -m: %v\n%s", err, meta)
	}
	for _, setting := range []string{"CGO_ENABLED=0", "-trimpath=true", "GOARCH=" + runtime.GOARCH} {
		if !strings.Contains(string(meta), "\tbuild\t"+setting+"\n") {
			t.Errorf("the build lacks %s:\n%s", setting, meta)
		}
	}
}

// A binary built for another architecture than the one asked for is refused.
func TestReleaseBuildChecksArch(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n[ \"$1\" != version ] || printf '\\tbuild\\tGOARCH=amd64\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for arch, passes := range map[string]bool{"amd64": true, "arm64": false} {
		cmd := exec.Command("packaging/release.sh", "build", "v1.2.3", "darwin", arch, filepath.Join(bin, "out"))
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		if out, err := cmd.CombinedOutput(); (err == nil) != passes {
			t.Errorf("an amd64 binary asked for as %s: %v\n%s", arch, err, out)
		}
	}
}
