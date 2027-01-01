// Package livedoc compiles one Markdown file into one self-contained HTML file.
//
// The stages are: parse Markdown (syntax.go), resolve every node that is not
// plain Markdown (resolve.go, rawhtml.go), evaluate the live program in the
// embedded engine (engine.go), and write the page (page.go). Each stage only
// reports problems; a document with problems produces no HTML.
package livedoc

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Problem is something wrong at one line of the Markdown source.
type Problem struct {
	Line    int
	Message string
}

// Problems is the error of a document that cannot be rendered.
type Problems []Problem

func (ps Problems) Error() string {
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = fmt.Sprintf("line %d: %s", p.Line, p.Message)
	}
	return strings.Join(lines, "\n")
}

func (ps Problems) sorted() Problems {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Line < ps[j].Line })
	return ps
}

// Options describe where a document comes from.
type Options struct {
	Dir  string // local image paths are relative to this directory
	Name string // file name offered when a reader downloads the source
}

// Result is a compiled document.
type Result struct {
	HTML     string
	Warnings Problems
}

// Compile turns Markdown into HTML. The error is a Problems value when the
// document itself is at fault.
func Compile(source []byte, opts Options) (Result, error) {
	if at := invalidUTF8(source); at >= 0 {
		return Result{}, Problems{{1 + bytes.Count(source[:at], []byte("\n")), "not valid UTF-8; save the file as UTF-8"}}
	}
	// Parsing works on a copy with plain newlines; the original bytes are what
	// the page carries.
	text := bytes.TrimPrefix(source, []byte("\ufeff"))
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	text = bytes.ReplaceAll(text, []byte("\r"), []byte("\n"))
	if len(bytes.TrimSpace(text)) == 0 {
		return Result{}, Problems{{1, "the document is empty"}}
	}
	engine, err := newEngine()
	if err != nil {
		return Result{}, err
	}
	c := &compiler{source: text, opts: opts, engine: engine, language: detectLanguage(text)}
	if err := c.resolve(); err != nil {
		return Result{}, err
	}
	html, err := c.page(source)
	if err != nil {
		return Result{}, err
	}
	return Result{HTML: html, Warnings: c.warnings.sorted()}, nil
}

func invalidUTF8(source []byte) int {
	for i := 0; i < len(source); {
		r, size := utf8.DecodeRune(source[i:])
		if r == utf8.RuneError && size == 1 {
			return i
		}
		i += size
	}
	return -1
}
