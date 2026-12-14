package main_test

// Tests of packaging/release.sh, the one place the Homebrew formula's text is
// written from: its dry run renders the formula with the repo's desc, or with
// the desc it is given, and refuses a desc that breaks the tap's standard.

import (
	"os/exec"
	"strings"
	"testing"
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
		{"The x binary: parses a command", "binary"},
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
	if _, stderr, err := dryRun(t, formulaDesc); err != nil {
		t.Errorf("dry run refused the repo's own desc: %s", stderr)
	}
}
