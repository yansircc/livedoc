package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const plainDoc = `{"sections":[{"type":"paragraph","text":"hello"}]}`

func TestRenderWritesOnlyTheNamedFile(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in/doc.json", plainDoc)
	neighbour := writeFile(t, dir, "out/report.json", "mine")
	out := filepath.Join(dir, "out", "report.html")
	mustRun(t, "render", in, "-o", out, "--no-open")
	if got := readFile(t, neighbour); got != "mine" {
		t.Fatalf("neighbouring JSON was overwritten: %q", got)
	}
	if got := tree(t, filepath.Join(dir, "out")); !reflect.DeepEqual(got, []string{"report.html", "report.json"}) {
		t.Fatalf("unexpected files: %v", got)
	}
	if !strings.Contains(readFile(t, out), `download="report.json"`) {
		t.Fatal("report does not offer its source under its own name")
	}
}

func TestRenderSourceJSONIsExplicit(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "doc.json", plainDoc)
	out := filepath.Join(dir, "report.html")
	source := filepath.Join(dir, "report.json")
	mustRun(t, "render", in, "-o", out, "--source-json", source, "--no-open")
	assertSameJSON(t, readFile(t, source), plainDoc)

	for name, args := range map[string][]string{
		"html over input":   {"render", in, "-o", in, "--no-open"},
		"source over input": {"render", in, "-o", out, "--source-json", in, "--no-open"},
		"source over html":  {"render", in, "-o", out, "--source-json", out, "--no-open"},
	} {
		if err := run(args); err == nil {
			t.Errorf("%s: expected refusal", name)
		}
	}
	if readFile(t, in) != plainDoc {
		t.Fatal("input was modified")
	}
}

func TestPipedInputSavesItsSourceAsANewFileOnly(t *testing.T) {
	dir := t.TempDir()
	html, source := filepath.Join(dir, "a.html"), filepath.Join(dir, "a.json")
	if _, _, err := runPiped(t, plainDoc, "render", "-o", html, "--no-open"); err != nil {
		t.Fatal(err)
	}
	assertSameJSON(t, readFile(t, source), plainDoc)

	before := readFile(t, html)
	other := `{"sections":[{"type":"paragraph","text":"other"}]}`
	if _, _, err := runPiped(t, other, "render", "-o", html, "--no-open"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if readFile(t, html) != before {
		t.Fatal("HTML changed although the source was refused")
	}
	assertSameJSON(t, readFile(t, source), plainDoc)

	// A taken name also blocks a report that does not exist yet.
	writeFile(t, dir, "b.json", "mine")
	if _, _, err := runPiped(t, plainDoc, "render", "-o", filepath.Join(dir, "b.html"), "--no-open"); err == nil {
		t.Fatal("expected refusal")
	}
	if got := tree(t, dir); !reflect.DeepEqual(got, []string{"a.html", "a.json", "b.json"}) || readFile(t, filepath.Join(dir, "b.json")) != "mine" {
		t.Fatalf("refusal changed files: %v", got)
	}

	// Naming the source replaces the default and may overwrite.
	named := writeFile(t, dir, "named.json", "old")
	if _, _, err := runPiped(t, other, "render", "-o", html, "--source-json", named, "--no-open"); err != nil {
		t.Fatal(err)
	}
	assertSameJSON(t, readFile(t, named), other)
	assertSameJSON(t, readFile(t, source), plainDoc)
}

func TestPipedInputLeavesNothingBehindWhenItCannotWrite(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "a.html"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runPiped(t, plainDoc, "render", "-o", filepath.Join(dir, "a.html"), "--no-open"); err == nil {
		t.Fatal("expected a directory target to fail")
	}
	if _, _, err := runPiped(t, plainDoc, "render", "-o", filepath.Join(dir, "report.json"), "--no-open"); err == nil {
		t.Fatal("expected a .json target to be refused")
	}
	if got := tree(t, dir); len(got) != 0 {
		t.Fatalf("left files behind: %v", got)
	}
}

func TestPipedInputWithStdoutOrTempOutput(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	out, _, err := runPiped(t, plainDoc, "render", "--stdout")
	if err != nil || !strings.HasPrefix(out, "<!doctype html>") {
		t.Fatalf("expected HTML on stdout, got %.40q, %v", out, err)
	}
	if got := tree(t, tmp); len(got) != 0 {
		t.Fatalf("--stdout wrote files: %v", got)
	}
	if _, _, err := runPiped(t, plainDoc, "render", "--no-open"); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, tmp); len(got) != 2 || stem(got[0]) != stem(got[1]) {
		t.Fatalf("expected one report with its source, got %v", got)
	}
}

func TestExtractNotesMissingModulesOnStderrOnly(t *testing.T) {
	computed := readFile(t, renderProject(t))
	old := strings.ReplaceAll(computed, `id="report-modules"`, `id="none"`)
	static := `<script id="report-data">` + plainDoc + `</script>`
	for name, c := range map[string]struct{ html, want, doc string }{
		"current": {computed, "--with-runtime -o", projectDoc},
		"old":     {old, "before v0.13", projectDoc},
		"static":  {static, "", plainDoc},
	} {
		stdout, stderr, err := runPiped(t, c.html, "extract")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		assertSameJSON(t, stdout, c.doc)
		if !strings.Contains(stderr, c.want) || (c.want == "") != (stderr == "") {
			t.Errorf("%s: unexpected note %q", name, stderr)
		}
	}
}

func TestDefaultOutputsNeverCollide(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	in := writeFile(t, t.TempDir(), "doc.json", plainDoc)
	mustRun(t, "render", in, "--no-open")
	mustRun(t, "render", in, "--no-open")
	if got := tree(t, tmp); len(got) != 2 {
		t.Fatalf("expected two separate reports and nothing else, got %v", got)
	}
}

// Sources exercise every rewrite the embedder performs.
var projectModules = map[string]string{
	"runtime/one.mjs": "\ufeff// 中文 </script> <!--\r\nexport\n  default defineOperator (\n{ name: \"one\", args: [], returns: \"text\", pure: true,\r\n" +
		"  tests: [{ args: [], returns: \"</SCRIPT><!--\" }],\n  run() { return \"</SCRIPT><!--\" } })\n// no newline at end",
	"runtime/nested/two.js": "export default defineOperator({ name: \"two\", args: [\"text\"], returns: \"text\", pure: true,\n" +
		"  tests: [{ args: [\"a\"], returns: \"a<\\\\/script>\" }],\n  run(x) { return x + \"<\\\\/script>\" } })\n",
}

const projectDoc = `{
 "title": "a </script> b <!-- c \\u003c d <\/script",
 "runtime": {"operators": ["./runtime/one.mjs", "runtime/nested/two.js"]},
 "cells": {
  "x": {"kind":"computed","type":"text","expr":{"call":"one","args":[]}},
  "y": {"kind":"computed","type":"text","expr":{"call":"two","args":[{"cell":"x"}]}},
  "n": {"kind":"input","type":"number","default":12345678901234567890.10}
 },
 "sections": [{"type":"stat","label":"y","value":{"$bind":"y"}},{"type":"input","bind":"n"}]
}`

func renderProject(t *testing.T) (html string) {
	t.Helper()
	dir := t.TempDir()
	for path, body := range projectModules {
		writeFile(t, dir, path, body)
	}
	in := writeFile(t, dir, "doc.json", projectDoc)
	html = filepath.Join(dir, "out.html")
	mustRun(t, "render", in, "-o", html, "--no-open")
	return html
}

func TestExtractWithRuntimeRestoresTheProject(t *testing.T) {
	html := renderProject(t)
	project := filepath.Join(t.TempDir(), "new", "project")
	mustRun(t, "extract", html, "--with-runtime", "-o", project+"/")

	if got := tree(t, project); !reflect.DeepEqual(got, []string{"report.json", "runtime/nested/two.js", "runtime/one.mjs"}) {
		t.Fatalf("unexpected project files: %v", got)
	}
	for path, want := range projectModules {
		if got := readFile(t, filepath.Join(project, path)); got != want {
			t.Errorf("%s changed:\n got %q\nwant %q", path, got, want)
		}
	}
	restored := readFile(t, filepath.Join(project, "report.json"))
	assertSameJSON(t, restored, projectDoc)
	if !strings.Contains(restored, "12345678901234567890.10") {
		t.Fatal("number literal was rewritten")
	}

	again := filepath.Join(t.TempDir(), "out.html")
	mustRun(t, "render", filepath.Join(project, "report.json"), "-o", again, "--no-open")
	if readFile(t, again) != readFile(t, html) {
		t.Fatal("restored project renders a different report")
	}
	for _, source := range projectModules {
		if body := strings.Split(source, "pure: true,")[1]; strings.Count(readFile(t, html), body[:12]) > 2 {
			t.Fatal("module code is embedded more than once")
		}
	}
}

func TestExtractDefaultsToJSONOnly(t *testing.T) {
	html := renderProject(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "doc.json")
	mustRun(t, "extract", html, "-o", out)
	assertSameJSON(t, readFile(t, out), projectDoc)
	if got := tree(t, dir); len(got) != 1 {
		t.Fatalf("plain extract wrote extra files: %v", got)
	}
}

func TestExtractWithRuntimeRefusesUnsafeTargets(t *testing.T) {
	html := renderProject(t)
	if err := run([]string{"extract", html, "--with-runtime"}); err == nil {
		t.Error("expected -o to be required")
	}
	occupied := t.TempDir()
	writeFile(t, occupied, "report.json", "mine")
	if err := run([]string{"extract", html, "--with-runtime", "-o", occupied}); err == nil {
		t.Error("expected non-empty directory to be refused")
	}
	if got := tree(t, occupied); len(got) != 1 || readFile(t, filepath.Join(occupied, "report.json")) != "mine" {
		t.Errorf("occupied directory was touched: %v", got)
	}
	if err := run([]string{"extract", html, "--with-runtime", "-o", html}); err == nil {
		t.Error("expected a file target to be refused")
	}
	empty := t.TempDir()
	mustRun(t, "extract", html, "--with-runtime", "-o", empty)
}

func TestExtractWithRuntimeRefusesTamperedReports(t *testing.T) {
	original := readFile(t, renderProject(t))
	replace := func(old, new string) string {
		if !strings.Contains(original, old) {
			t.Fatalf("fixture no longer contains %q", old)
		}
		return strings.ReplaceAll(original, old, new)
	}
	for name, html := range map[string]string{
		"parent path":       replace("./runtime/one.mjs", "../runtim/one.mjs"),
		"absolute path":     replace("./runtime/one.mjs", "/tmp/runtime1.mjs"),
		"other extension":   replace("./runtime/one.mjs", "./runtime/one.txt"),
		"duplicate path":    replace("runtime/nested/two.js", "./runtime/one.mjs"),
		"changed code":      replace("run(x)", "run(y)"),
		"module undeclared": replace(`"operators":["./runtime/one.mjs",`, `"operators":[`),
		"record missing":    replace(`id="report-modules"`, `id="other"`),
		"code missing":      replace(`id="report-operators"`, `id="other"`),
		"record range":      replace(`"len":`, `"len":9`),
		"record negative":   replace(`"at":`, `"at":-`),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			in := writeFile(t, dir, "bad.html", html)
			if err := run([]string{"extract", in, "--with-runtime", "-o", filepath.Join(dir, "project")}); err == nil {
				t.Fatal("expected refusal")
			}
			if got := tree(t, dir); !reflect.DeepEqual(got, []string{"bad.html"}) {
				t.Fatalf("refusal left files behind: %v", got)
			}
		})
	}
}

// Shape of reports written before module records existed.
func TestExtractOldReports(t *testing.T) {
	dir := t.TempDir()
	static := writeFile(t, dir, "static.html",
		`<script type="application/json" id="report-data">{"title":"<\/script> <\!--","sections":[]}</script>`)
	out := filepath.Join(dir, "static.json")
	mustRun(t, "extract", static, "-o", out)
	assertSameJSON(t, readFile(t, out), `{"title":"</script> <!--","sections":[]}`)
	mustRun(t, "extract", static, "--with-runtime", "-o", filepath.Join(dir, "static"))

	computed := writeFile(t, dir, "computed.html",
		`<script type="application/json" id="report-data">{"runtime":{"operators":["./a.mjs"]},"sections":[]}</script><script>(function(){})()</script>`)
	mustRun(t, "extract", computed, "-o", filepath.Join(dir, "computed.json"))
	err := run([]string{"extract", computed, "--with-runtime", "-o", filepath.Join(dir, "computed")})
	if err == nil || !strings.Contains(err.Error(), "no module record") {
		t.Fatalf("expected a clear refusal, got %v", err)
	}
}

func TestValidateArrayBindingNeedsArrayCell(t *testing.T) {
	for _, section := range []string{
		`{"type":"list","items":{"$bind":"n"}}`,
		`{"type":"table","columns":["a"],"rows":{"$bind":"n"}}`,
		`{"type":"timeline","items":{"$bind":"n"}}`,
		`{"type":"definition","items":{"$bind":"n"}}`,
		`{"type":"faq","items":{"$bind":"n"}}`,
	} {
		path := writeTempDoc(t, `{"cells":{"n":{"kind":"input","type":"number","default":1}},"sections":[`+section+`]}`)
		if err := cmdValidate([]string{path}); err == nil || !strings.Contains(err.Error(), "array-bind-type") {
			t.Errorf("%s: expected array-bind-type, got %v", section, err)
		}
	}
}

// runPiped runs the CLI with stdin, stdout, and stderr connected to files.
func runPiped(t *testing.T, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	dir := t.TempDir()
	files := make([]*os.File, 3)
	for i, name := range []string{"stdin", "stdout", "stderr"} {
		f, openErr := os.Create(filepath.Join(dir, name))
		if openErr != nil {
			t.Fatal(openErr)
		}
		defer f.Close()
		files[i] = f
	}
	if _, err := files[0].WriteString(stdin); err != nil {
		t.Fatal(err)
	}
	if _, err := files[0].Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	in, out, errOut := os.Stdin, os.Stdout, os.Stderr
	defer func() { os.Stdin, os.Stdout, os.Stderr = in, out, errOut }()
	os.Stdin, os.Stdout, os.Stderr = files[0], files[1], files[2]
	err = run(args)
	return readFile(t, files[1].Name()), readFile(t, files[2].Name()), err
}

func mustRun(t *testing.T, args ...string) {
	t.Helper()
	if err := run(args); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
}

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := writeNewFile(path, body); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func tree(t *testing.T, root string) []string {
	t.Helper()
	files := []string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(root, path)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func assertSameJSON(t *testing.T, got, want string) {
	t.Helper()
	decode := func(s string) any {
		d := json.NewDecoder(strings.NewReader(s))
		d.UseNumber()
		var v any
		if err := d.Decode(&v); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, s)
		}
		return v
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Fatalf("JSON differs:\n got %s\nwant %s", got, want)
	}
}
