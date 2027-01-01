package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yansircc/livedoc/internal/livedoc"
)

func invoke(stdin string, args ...string) (stdout, stderr string, err error) {
	var out, diagnostics bytes.Buffer
	err = run(args, strings.NewReader(stdin), &out, &diagnostics)
	return out.String(), diagnostics.String(), err
}

func write(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRoundTrip(t *testing.T) {
	source := "\ufeff# 标题\r\n\r\n正文\r\n"
	doc := write(t, "稿.md", source)
	page := filepath.Join(filepath.Dir(doc), "稿.html")
	back := filepath.Join(filepath.Dir(doc), "back.md")
	if _, stderr, err := invoke("", "render", doc, "-o", page, "--no-open"); err != nil || stderr != "wrote "+page+"\n" {
		t.Fatalf("%v %q", err, stderr)
	}
	if html, _ := os.ReadFile(page); !bytes.Contains(html, []byte(`download="稿.md"`)) {
		t.Error("the page does not offer its source under its own name")
	}
	if _, _, err := invoke("", "extract", page, "-o", back); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(back); string(got) != source {
		t.Errorf("extracted %q", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(doc))
	if len(entries) != 3 {
		t.Errorf("render left extra files: %v", entries)
	}
}

func TestPipes(t *testing.T) {
	html, _, err := invoke("# A", "render", "--stdout")
	if err != nil {
		t.Fatal(err)
	}
	if source, _, err := invoke(html, "extract", "-"); err != nil || source != "# A" {
		t.Errorf("%q %v", source, err)
	}
}

func TestImagesAreRelativeToTheDocument(t *testing.T) {
	doc := write(t, "a.md", "![x](a%20b.svg)")
	if err := os.WriteFile(filepath.Join(filepath.Dir(doc), "a b.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if html, _, err := invoke("", "render", doc, "--stdout"); err != nil || !strings.Contains(html, "data:image/svg+xml;base64,") {
		t.Error(err)
	}
}

func TestProblemsStopRendering(t *testing.T) {
	doc := write(t, "a.md", "ok\n\n![x](https://a/b.png)\n")
	page := filepath.Join(filepath.Dir(doc), "a.html")
	_, stderr, err := invoke("", "render", doc, "-o", page, "--no-open")
	var problems livedoc.Problems
	if !errors.As(err, &problems) || !strings.HasPrefix(stderr, doc+":3: image ") {
		t.Errorf("%v %q", err, stderr)
	}
	if _, err := os.Stat(page); err == nil {
		t.Error("a broken document still produced a page")
	}
	if _, stderr, err = invoke("[x](#y)", "validate"); err != nil || stderr != "stdin:1: warning: no heading matches the link #y\nok\n" {
		t.Errorf("%v %q", err, stderr)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{}, {"frobnicate"}, {"render", "a.json"}, {"render", "a.md", "b.md"}, {"render", "a.md", "-o"},
		{"render", "a.md", "-o", "b.md"}, {"render", "a.md", "-o", "b.html", "--stdout"}, {"validate", "a.md", "-o", "x.html"},
		{"validate", "--no-open"}, {"extract", "a.md"}, {"extract", "a.html", "-o", "a.html"}, {"schema"}, {"recipe"},
	} {
		if _, _, err := invoke("", args...); !errors.As(err, &usageError{}) {
			t.Errorf("%v: %v is not a usage error", args, err)
		}
	}
	if _, _, err := invoke("", "validate", "missing.md"); err == nil || errors.As(err, &usageError{}) {
		t.Errorf("a missing file is not a usage error: %v", err)
	}
}
