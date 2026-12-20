package read

import (
	"bytes"
	"errors"
	"testing"
)

// Read normalizes what it returns: a leading UTF-8 BOM is stripped, CRLF and
// bare CR become LF (both at once shrink 10 bytes to 5), and anything else,
// BOM-shaped bytes mid-document and LF-only UTF-8 included, comes back
// byte for byte.
func TestReadNormalizesBOMAndLineEndingsOnly(t *testing.T) {
	bom := "\xEF\xBB\xBF"
	cases := []struct {
		name, in, want string
	}{
		{"leading-bom-stripped", bom + "hello", "hello"},
		{"crlf-to-lf", "a\r\nb\r\nc", "a\nb\nc"},
		{"bare-cr-to-lf", "a\rb\rc", "a\nb\nc"},
		{"bom-and-crlf", bom + "a\r\nb\r\nc", "a\nb\nc"},
		{"mid-document-bom-left-alone", "hello" + bom + "world", "hello" + bom + "world"},
		{"lf-only-round-trips", "# heading\n\nparagraph with utf-8: héllo wörld\n\n- item 1\n- item 2\n", "# heading\n\nparagraph with utf-8: héllo wörld\n\n- item 1\n- item 2\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Read(bytes.NewReader([]byte(c.in)), "-")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// Invalid UTF-8 returns a nil slice and a typed *ReadError carrying the path
// it was given and the first invalid byte's line, column and offset: a
// leading one at 1:1, offset 0.
func TestInvalidUTF8ReturnsTypedReadError(t *testing.T) {
	cases := []struct {
		name, in, path    string
		line, col, offset int
		msg, text         string
	}{
		{"leading", "\xFF", "-", 1, 1, 0, "invalid utf-8 byte at offset 0", "-:1:1: invalid utf-8 byte at offset 0"},
		{"mid-document", "hi\nworld\xC3\x28", "/path/to/file.md", 2, 6, 8, "invalid utf-8 byte at offset 8", "/path/to/file.md:2:6: invalid utf-8 byte at offset 8"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Read(bytes.NewReader([]byte(c.in)), c.path)
			if got != nil {
				t.Errorf("on error, returned slice should be nil, got %q", got)
			}
			var re *ReadError
			if !errors.As(err, &re) {
				t.Fatalf("expected *ReadError, got %T: %v", err, err)
			}
			if re.Path != c.path {
				t.Errorf("Path: got %q, want %q", re.Path, c.path)
			}
			if re.Line != c.line || re.Col != c.col || re.Offset != c.offset {
				t.Errorf("position: got line=%d col=%d offset=%d, want %d,%d,%d", re.Line, re.Col, re.Offset, c.line, c.col, c.offset)
			}
			if re.Msg != c.msg {
				t.Errorf("Msg: got %q, want %q", re.Msg, c.msg)
			}
			if err.Error() != c.text {
				t.Errorf("Error(): got %q, want %q", err.Error(), c.text)
			}
		})
	}
}
