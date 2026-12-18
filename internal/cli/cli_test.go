package cli

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"
)

// run is a small test helper that wraps cli.Run with byte buffers for the
// three IO streams, mirroring the way main.go will call into cli.Run with
// the process globals. Tests assert on the buffers' bytes and the returned
// exit code; cli.Run never calls os.Exit (per the PRD's "no module reaches
// into process globals" rule).
func run(t *testing.T, argv []string, stdin string) (stdout, stderr string, exit int) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	inBuf := strings.NewReader(stdin)
	exit = Run(argv, inBuf, &outBuf, &errBuf)
	return outBuf.String(), errBuf.String(), exit
}

// wantEnvelopeNoPosition is the v1 ship criterion's exact stdout for
// `md2json --no-position < empty.md`: no `position` key on root.
const wantEnvelopeNoPosition = `{"frontmatter":null,"ast":{"type":"root","children":[]}}`

// wantEnvelopeDefault is the v1 ship criterion's exact stdout for default
// `md2json < empty.md`: same envelope but with a zero-width `position` on root.
const wantEnvelopeDefault = `{"frontmatter":null,"ast":{"type":"root","children":[],"position":{"start":{"line":1,"column":1,"offset":0},"end":{"line":1,"column":1,"offset":0}}}}`

// S03 Test 1 (tracer bullet, criterion #2): empty stdin in DEFAULT mode (no
// flags) produces the envelope WITH a zero-width `position` on `root`. This is
// the v1 ship criterion's second half and is what drives the real pipeline
// (parse → translate → emit) into existence: S01's hard-coded envelope had no
// `position`, so this test is RED until translate/emit produce real position
// info on the root node.
func TestEmptyStdinDefaultEmitsEnvelopeWithPosition(t *testing.T) {
	stdout, stderr, exit := run(t, []string{"md2json"}, "")
	if stdout != wantEnvelopeDefault {
		t.Errorf("stdout mismatch\n  got:  %q\n  want: %q", stdout, wantEnvelopeDefault)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty, got %q", stderr)
	}
	if exit != 0 {
		t.Errorf("exit code: got %d, want 0", exit)
	}
}

// S03 Test 2 (criterion #3): --frontmatter-only on an empty document emits
// just the JSON literal `null` (no envelope, no trailing newline), exit 0.
// The flag short-circuits BEFORE translate per the PRD pipeline rule. This
// pins the scalar-passthrough rule for the null case; later slices add the
// non-null scalar cases (string/number/bool) under S09.
func TestFrontmatterOnlyEmptyDocEmitsNull(t *testing.T) {
	stdout, stderr, exit := run(t, []string{"md2json", "--frontmatter-only"}, "")
	wantStdout := "null"
	if stdout != wantStdout {
		t.Errorf("stdout mismatch\n  got:  %q\n  want: %q", stdout, wantStdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty, got %q", stderr)
	}
	if exit != 0 {
		t.Errorf("exit code: got %d, want 0", exit)
	}
}

// S12 Test 7 (criterion #7): when an error carries a line but no column
// (`col == 0` while `line > 0`), the canonical stderr line rounds the column
// up to `1` — never `:0:` for a real line. The `:0:0:` sentinel is reserved
// for the document-scoped no-position case where BOTH line and column are
// absent. This is a direct unit test against the rendering helper since the
// rounding-up rule is a property of the rendering path itself.
func TestPositionedErrorRoundsUnknownColumnUpToOne(t *testing.T) {
	cases := []struct {
		name string
		line int
		col  int
		want string
	}{
		{"line-with-col", 5, 3, "md2json: post.md:5:3: oops\n"},
		// line known, col unknown → column rounds up to 1.
		{"line-only-col-zero", 5, 0, "md2json: post.md:5:1: oops\n"},
		// document-scoped no-position sentinel: both 0 → 0:0 preserved.
		{"no-position-sentinel", 0, 0, "md2json: post.md:0:0: oops\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			writePositionedError(&buf, "post.md", c.line, c.col, "oops")
			if buf.String() != c.want {
				t.Errorf("got  %q\nwant %q", buf.String(), c.want)
			}
		})
	}
}

func TestStdinReadFailureIsDocumentScoped(t *testing.T) {
	var out, stderr bytes.Buffer
	exit := Run([]string{"md2json"}, iotest.ErrReader(errIO), &out, &stderr)
	if exit != 1 || out.Len() != 0 {
		t.Errorf("got exit %d, stdout %q, want exit 1 and empty stdout", exit, out.String())
	}
	if want := "md2json: -:0:0: " + errIO.Error() + "\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// failingWriter is an io.Writer that returns an error on every Write. Used to
// drive emit.Emit into its error branch so the cli's document-scoped error
// rendering (the `:0:0:` sentinel branch) becomes observable end-to-end.
type failingWriter struct{}

func (failingWriter) Write(p []byte) (int, error) {
	return 0, errIO
}

var errIO = stubError("simulated I/O failure")

type stubError string

func (e stubError) Error() string { return string(e) }

// S12 Test 6 (criterion #6): a document-scoped error (no line/column
// information available) renders as `md2json: <path>:0:0: <msg>` on stderr
// and exits 1. We exercise the path through an io.Writer that fails: emit
// returns an error, cli's `writeDocScopedError` branch fires, and the stderr
// line uses the `:0:0:` sentinel with the stdin path token `-`. Both emit
// calls are driven: the envelope's and `--frontmatter-only`'s short-circuit.
func TestDocumentScopedErrorUsesZeroPositionSentinel(t *testing.T) {
	for _, argv := range [][]string{
		{"md2json"},
		{"md2json", "--frontmatter-only"},
	} {
		t.Run(strings.Join(argv, " "), func(t *testing.T) {
			var errBuf bytes.Buffer
			inBuf := strings.NewReader("")
			exit := Run(argv, inBuf, failingWriter{}, &errBuf)
			if exit != 1 {
				t.Errorf("exit code: got %d, want 1 (document-scoped error)", exit)
			}
			stderr := errBuf.String()
			canonical := regexp.MustCompile(`^md2json: ([^:]+):(\d+):(\d+): (.+)\n$`)
			m := canonical.FindStringSubmatch(stderr)
			if m == nil {
				t.Fatalf("stderr does not match canonical regex: %q", stderr)
			}
			// Stdin source → path token is `-` (CONTEXT.md "Error format").
			if m[1] != "-" {
				t.Errorf("stdin-source document-scoped error <path>: got %q, want %q", m[1], "-")
			}
			// Document-scoped, no position → `:0:0:` sentinel.
			if m[2] != "0" || m[3] != "0" {
				t.Errorf("document-scoped error position: got %s:%s, want 0:0", m[2], m[3])
			}
		})
	}
}

// S12 Test 4 (criterion #2): `-h` / `--help` writes a usage message to stdout
// that names every v1 flag and the positional `FILE` / `-` convention. Exit 0,
// stderr empty. Both forms produce identical output.
func TestHelpFlagPrintsUsageNamingEveryFlag(t *testing.T) {
	want := []string{
		// Every v1 flag name (CONTEXT.md "v1 flags") must appear in the
		// usage text so users can see the complete contract from -h.
		"-o", "--output",
		"--pretty",
		"--no-position",
		"--frontmatter-only",
		"-h", "--help",
		"-V", "--version",
		// The positional FILE / stdin sentinel convention (PRD US 1, 2; CLI
		// contract glossary entry).
		"FILE",
	}
	for _, flag := range []string{"-h", "--help"} {
		t.Run(flag, func(t *testing.T) {
			stdout, stderr, exit := run(t, []string{"md2json", flag}, "")
			if exit != 0 {
				t.Errorf("exit code: got %d, want 0", exit)
			}
			if stderr != "" {
				t.Errorf("stderr should be empty on -h/--help, got %q", stderr)
			}
			if stdout == "" {
				t.Fatalf("stdout should not be empty on %s", flag)
			}
			for _, frag := range want {
				if !strings.Contains(stdout, frag) {
					t.Errorf("usage missing %q\nfull stdout:\n%s", frag, stdout)
				}
			}
			// Mention of the `-` stdin sentinel: the CONTEXT.md "CLI
			// contract" entry pins `FILE=-` as the stdin sentinel. The
			// usage text must surface that convention somewhere (so the
			// `-` literal appears).
			if !strings.Contains(stdout, "-") {
				t.Errorf("usage missing the stdin `-` sentinel mention\nfull stdout:\n%s", stdout)
			}
		})
	}
	// Both forms must agree byte-for-byte (one source of truth).
	stdoutShort, _, _ := run(t, []string{"md2json", "-h"}, "")
	stdoutLong, _, _ := run(t, []string{"md2json", "--help"}, "")
	if stdoutShort != stdoutLong {
		t.Errorf("-h and --help produced different output:\n-h: %q\n--help: %q", stdoutShort, stdoutLong)
	}
}

// S12 Test 3 (criterion #1): `-o out.json post.md` writes the JSON envelope
// to `out.json` (creating/truncating as needed), nothing on stdout, exit 0.
// Both -o and --output accept a separate path or an equals sign.
func TestOutputFlagWritesEnvelopeToFile(t *testing.T) {
	tmp := t.TempDir()
	cases := []struct {
		name string
		mk   func(outPath string) []string
	}{
		{"short", func(p string) []string { return []string{"md2json", "--no-position", "-o", p} }},
		{"long", func(p string) []string { return []string{"md2json", "--no-position", "--output", p} }},
		{"short-equals", func(p string) []string { return []string{"md2json", "-o=" + p, "--no-position"} }},
		{"long-equals", func(p string) []string { return []string{"md2json", "--no-position", "--output=" + p} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			outPath := tmp + "/out-" + c.name + ".json"
			// An existing file is truncated, then rewritten.
			if err := os.WriteFile(outPath, []byte("STALE BYTES THAT MUST BE REMOVED"), 0o644); err != nil {
				t.Fatalf("seed file: %v", err)
			}
			stdout, stderr, exit := run(t, c.mk(outPath), "")
			if exit != 0 {
				t.Errorf("exit code: got %d, want 0; stderr=%q", exit, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout should be empty when -o is set, got %q", stdout)
			}
			if stderr != "" {
				t.Errorf("stderr should be empty on success, got %q", stderr)
			}
			got, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output file: %v", err)
			}
			if string(got) != wantEnvelopeNoPosition {
				t.Errorf("output file contents mismatch\n  got:  %q\n  want: %q", got, wantEnvelopeNoPosition)
			}
		})
	}
}

func TestOutputDirectoryPreInputUsageError(t *testing.T) {
	dir := t.TempDir()
	const input = "unread"
	in := strings.NewReader(input)
	var out, stderr bytes.Buffer
	exit := Run([]string{"md2json", "-o", dir}, in, &out, &stderr)
	if exit != 2 || out.Len() != 0 || in.Len() != len(input) {
		t.Errorf("want exit 2, empty stdout and untouched input, got exit %d, stdout %q, %d unread bytes", exit, out.String(), in.Len())
	}
	if msg := stderr.String(); !regexp.MustCompile(`^md2json: md2json:0:0: .+\n$`).MatchString(msg) || !strings.Contains(msg, dir) {
		t.Errorf("want pre-input error naming %q, got %q", dir, msg)
	}
}

// S12 Test 2 (criterion #5 + criterion #9 pre-input half): a missing /
// unreadable FILE (error raised before any bytes are read) is a pre-input
// usage error: `<path>` is the literal `md2json`, position is `:0:0:`, exit
// code is 2, stdout is empty.
func TestMissingFilePreInputUsageError(t *testing.T) {
	tmp := t.TempDir()
	path := tmp + "/nope.md"
	stdout, stderr, exit := run(t, []string{"md2json", path}, "")
	if stdout != "" {
		t.Errorf("stdout should be empty on usage error, got %q", stdout)
	}
	if exit != 2 {
		t.Errorf("exit code: got %d, want 2", exit)
	}
	canonical := regexp.MustCompile(`^md2json: ([^:]+):(\d+):(\d+): (.+)\n$`)
	m := canonical.FindStringSubmatch(stderr)
	if m == nil {
		t.Fatalf("stderr does not match canonical regex: %q", stderr)
	}
	if m[1] != "md2json" {
		t.Errorf("pre-input usage error <path> token: got %q, want %q", m[1], "md2json")
	}
	if m[2] != "0" || m[3] != "0" {
		t.Errorf("pre-input usage error position: got %s:%s, want 0:0", m[2], m[3])
	}
}

// Test 5 (criterion #4): each known v1 flag is recognized and exits 0.
// Covered: --no-position, --pretty, --frontmatter-only; -o/--output in its
// four forms is TestOutputFlagWritesEnvelopeToFile's (exit 0 among its
// assertions). The behavior of each is pinned by later slices.
func TestKnownFlagsRecognizedAsNoop(t *testing.T) {
	cases := []struct {
		name string
		argv []string
	}{
		{"no-position", []string{"md2json", "--no-position"}},
		{"pretty", []string{"md2json", "--pretty"}},
		{"frontmatter-only", []string{"md2json", "--frontmatter-only"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, stderr, exit := run(t, c.argv, "")
			if exit != 0 {
				t.Errorf("exit code: got %d, want 0; stderr=%q", exit, stderr)
			}
		})
	}
}

// Malformed YAML frontmatter renders at the YAML error's source line, the
// column rounded up to 1, exit 1 (CONTEXT.md "Invalid frontmatter (policy)").
func TestInvalidFrontmatterReportsSourceLine(t *testing.T) {
	stdout, stderr, exit := run(t, []string{"md2json"}, "---\ntitle: \"unclosed\n---\n")
	want := "md2json: -:3:1: invalid frontmatter: found unexpected end of stream\n"
	if stderr != want || stdout != "" || exit != 1 {
		t.Errorf("got stdout %q, stderr %q, exit %d; want stderr %q, exit 1", stdout, stderr, exit, want)
	}
}

// After `--`, an argument that looks like a flag is the input file's path.
func TestDoubleDashMakesFlagLikeArgumentAPath(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("--pretty", []byte("# h\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, exit := run(t, []string{"md2json", "--no-position", "--", "--pretty"}, "")
	want := `{"frontmatter":null,"ast":{"type":"root","children":[{"type":"heading","depth":1,"children":[{"type":"text","value":"h"}]}]}}`
	if stdout != want || stderr != "" || exit != 0 {
		t.Errorf("got stdout %q, stderr %q, exit %d; want stdout %q", stdout, stderr, exit, want)
	}
}

// Empty input under `--no-position` emits exactly the no-position envelope,
// exit 0, whether it comes from stdin, from the `-` stdin sentinel, or from
// a positional FILE read off disk. The first is the v1 ship criterion's
// first half.
func TestEmptyInputNoPositionEmitsEnvelope(t *testing.T) {
	emptyFile := t.TempDir() + "/any.md"
	if err := os.WriteFile(emptyFile, nil, 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	cases := []struct {
		name string
		argv []string
	}{
		{"stdin", []string{"md2json", "--no-position"}},
		{"dash-sentinel", []string{"md2json", "--no-position", "-"}},
		{"positional-file", []string{"md2json", "--no-position", emptyFile}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stdout, stderr, exit := run(t, c.argv, "")
			if stdout != wantEnvelopeNoPosition {
				t.Errorf("stdout mismatch\n  got:  %q\n  want: %q", stdout, wantEnvelopeNoPosition)
			}
			if stderr != "" {
				t.Errorf("stderr should be empty, got %q", stderr)
			}
			if exit != 0 {
				t.Errorf("exit code: got %d, want 0", exit)
			}
		})
	}
}

// Invalid UTF-8 on stdin is a hard error: nothing on stdout, the canonical
// positioned stderr line with the `-` path token, exit 1. A leading invalid
// byte sits at 1:1, offset 0; one mid-document at its own line and column.
func TestInvalidUTF8StdinHardErrors(t *testing.T) {
	cases := []struct {
		name, in, stderr string
	}{
		{"leading", "\xFF", "md2json: -:1:1: invalid utf-8 byte at offset 0\n"},
		{"mid-document", "hi\nworld\xC3\x28", "md2json: -:2:6: invalid utf-8 byte at offset 8\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stdout, stderr, exit := run(t, []string{"md2json"}, c.in)
			if stdout != "" {
				t.Errorf("stdout should be empty on hard error, got %q", stdout)
			}
			if stderr != c.stderr {
				t.Errorf("stderr mismatch\n  got:  %q\n  want: %q", stderr, c.stderr)
			}
			if exit != 1 {
				t.Errorf("exit code: got %d, want 1", exit)
			}
		})
	}
}

// An unknown flag, or a value-bound flag with no value after it, is a
// pre-input usage error: the stderr line uses the literal program name
// `md2json` as the `<path>` token and the `:0:0:` sentinel, exit 2 (usage
// error, distinct from 1 = document-scoped parse error), and stdout stays
// empty so callers branching on `$?` don't see a stray byte. Long and short
// forms alike; the message names the flag and what is wrong with it.
func TestUnknownFlagPreInputUsageError(t *testing.T) {
	cases := []struct{ flag, msg string }{
		{"--no-such-flag", "unknown flag --no-such-flag"},
		{"-z", "unknown flag -z"},
		{"-o", "flag -o requires a value"},
		{"--output", "flag --output requires a value"},
	}
	for _, c := range cases {
		t.Run(c.flag, func(t *testing.T) {
			stdout, stderr, exit := run(t, []string{"md2json", c.flag}, "")
			if stdout != "" {
				t.Errorf("stdout should be empty on usage error, got %q", stdout)
			}
			if exit != 2 {
				t.Errorf("exit code: got %d, want 2", exit)
			}
			canonical := regexp.MustCompile(`^md2json: ([^:]+):(\d+):(\d+): (.+)\n$`)
			m := canonical.FindStringSubmatch(stderr)
			if m == nil {
				t.Fatalf("stderr does not match canonical regex: %q", stderr)
			}
			if m[1] != "md2json" {
				t.Errorf("pre-input usage error <path> token: got %q, want %q", m[1], "md2json")
			}
			if m[2] != "0" || m[3] != "0" {
				t.Errorf("pre-input usage error position: got %s:%s, want 0:0", m[2], m[3])
			}
			if !strings.Contains(m[4], c.msg) {
				t.Errorf("stderr message: got %q, want it to say %q", m[4], c.msg)
			}
		})
	}
}
