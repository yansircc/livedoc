package livedoc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func compileText(t *testing.T, source string) Result {
	t.Helper()
	result, err := Compile([]byte(source), Options{Dir: "../../testdata", Name: "doc.md"})
	if err != nil {
		t.Fatalf("%v\n--- source\n%s", err, source)
	}
	return result
}

// body is the visible document without the embedded source and scripts.
func body(html string) string {
	html = html[strings.Index(html, "<main>"):]
	return html[:strings.Index(html, "</main>")]
}

var markupRE = regexp.MustCompile(`<[^>]*>`)

func visible(html string) string { return markupRE.ReplaceAllString(body(html), "") }

func live(statements, prose string) string {
	return "```live\n" + statements + "\n```\n\n" + prose + "\n"
}

func TestValues(t *testing.T) {
	for _, tc := range []struct{ statements, prose, want string }{
		{"a = 0.1 + 0.2", "{{a}}", "0.3"},
		{"a = 0.3 - 0.1 - 0.2\ntest a == 0", "{{a}}", "0"},
		{"a = 1.005", "{{a : 0.00}}", "1.01"},
		{"a = -1.005", "{{a : 0.00}}", "-1.01"},
		{"a = -0.001", "{{a : 0.00}}", "0.00"},
		{"a = 1234567.891", "{{a : ,0.0}} {{a : ,}} {{a : 0}}", "1,234,567.9 1,234,567.891 1234568"},
		{"a = 999.995", "{{a : ,0.00}}", "1,000.00"},
		{"a = 12.345%", "{{a : 0.0%}} {{a : %}} {{a}}", "12.3% 12.345% 0.12345"},
		{"input a = 3.5%", "{{a}} {{a * 100}}", "3.5% 3.5"},
		{"a = 2 ^ 3 ^ 2", "{{a}}", "512"},
		{"a = -2 ^ 2", "{{a}}", "-4"},
		{"a = 2 ^ -1", "{{a}}", "0.5"},
		{"a = 10 - 4 - 3", "{{a}}", "3"},
		{"a = mod(-1, 3)", "{{a}}", "2"},
		{"a = mod(0.3, 0.1)", "{{a}}", "0"},
		{"a = round(2.675, 2)", "{{a}}", "2.68"},
		{"a = floor(0.29 * 100)", "{{a}}", "29"},
		{"a = min(3, 1, 2) + max(4) + abs(-1) + ceil(0.1) + sqrt(4)", "{{a}}", "9"},
		{"b = a * 2\na = 1", "{{b}}", "2"},
		{"f(x) = g(x) + 1\ng(x) = x * 2", "{{f(3)}}", "7"},
		{"same(x) = x", `{{same("t")}}{{same(1)}}`, "t1"},
		{`a = if 1 < 2 and not (1 == 2) or false then "y" else "n"`, "{{a}}", "y"},
		{`a = if 0 == 0 then 5 else 1/0`, "{{a}}", "5"},
		{`n = 3` + "\n" + `a = "共 {{n : 0.0}} {{if n > 2 then "多" else "少"}} \{{n}} \"q\""`, "{{a}}", `共 3.0 多 {{n}} &#34;q&#34;`},
		{"a =\n  1 +\n\n  # note\n  2 # tail", "{{a}}", "3"},
		{`input a = "<b>"`, "{{a}}", "&lt;b&gt;"},
		{"constructor = 1\nline = 2\n__proto__ = 3", "{{constructor}}{{line}}{{__proto__}}", "123"},
	} {
		html := body(compileText(t, live(tc.statements, tc.prose)).HTML)
		got := strings.TrimSpace(markupRE.ReplaceAllString(html[strings.LastIndex(html, "<p>"):], ""))
		if got != tc.want {
			t.Errorf("%s | %s: got %q, want %q", tc.statements, tc.prose, got, tc.want)
		}
	}
}

// Every problem names its own line.
func TestProblems(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"", "line 1: the document is empty"},
		{"a\n\xff", "line 2: not valid UTF-8"},
		{live("a = b", ""), `line 2: "b" is not defined`},
		{live("a = b\nb = c\nc = a", "{{a}}"), "circular definition: a → b → c → a"},
		{live("f(x) = f(x)", ""), "circular definition: f → f"},
		{live("a = 1\na = 2", ""), `line 3: "a" is already defined on line 2`},
		{live("min = 2", ""), "built-in function"},
		{live("if = 2", ""), "keyword"},
		{live(`a = 1 + "x"`, ""), `line 2: "+" (join text with`},
		{live(`a = if true then 1 else "x"`, ""), `"then" gives a number but "else" gives text`},
		{live("a = if 1 then 2 else 3", ""), `"if" needs true/false`},
		{live("a = min()", ""), "expected a value"},
		{live("a = round(1, 2, 3)", ""), "takes 1 to 2 argument(s), not 3"},
		{live("f(x) = x", "{{f}}"), `line 5: "f" is a function`},
		{live("a = 1", "{{a(1)}}"), `"a" is a value, not a function`},
		{live("a = 1", "x\n{{a : 0.000.0}}"), "line 6: unknown format"},
		{live(`a = "t"`, "{{a : 0.0}}"), "needs a number"},
		{live("a = true", "{{a}}"), "has no text of its own"},
		{live("a = 1", "{{a"), "line 5: {{ is never closed"},
		{live("a = 1", "{{}}"), "line 5: expected a value"},
		{live("a = 1", "| x |\n|---|\n| {{b}} |"), `line 7: "b" is not defined`},
		{live("a = 1", "- x\n- {{b}}"), `line 6: "b" is not defined`},
		{live("a = 1", "<details>\n<summary>{{b}}</summary>\n</details>"), `line 6: "b" is not defined`},
		{live("a = 1", "$x {{a}}$"), "line 5: formulas cannot contain"},
		{"> ```live\n> a = 1\n> b = c\n> ```\n", `line 3: "c" is not defined`},
		{live("a = 1/0", ""), "division by zero"},
		{live("a = sqrt(-1)", ""), "no finite result"},
		{live("a = 3万", ""), `between 3 and "万"`},
		{live("a = max（1，2）", ""), "full-width"},
		{live("a = 1 = 2", ""), "compare with =="},
		{live("a = 1 < 2 < 3", ""), `join comparisons with "and"`},
		{live(`a = "x`, ""), "missing its closing"},
		{live("a =\n  1 +\n  *", ""), `line 4: expected a value, found "*"`},
		{live("input a = 5 in 1..3", ""), "outside 1..3"},
		{live("input a = 5 in 9..3", ""), "low to high"},
		{live(`input a = "x" in "y" | "z"`, ""), "outside y | z"},
		{live(`input a = "x" in "x"`, ""), "another choice"},
		{live("input a = 1 + 2", ""), "expected the end"},
		{live("a = 1\ntest a == 2", ""), "line 3: test failed: left side is 1, right side is 2"},
		{live("a = 1\ntest a", ""), "test needs true/false"},
		{live("input a = 1 in 0..2\ntest a == 9 with a = 9", ""), `9 is not allowed for "a" (0..2)`},
		{live("a = 1\ntest a == 1 with a = 1", ""), "is not an input"},
		{live("a = "+strings.Repeat("(", 300)+"1"+strings.Repeat(")", 300), ""), "nested too deeply"},
		{live(doubling(40), ""), "too much repeated computation"},
		{"$$\nx", "line 1: $$ is never closed"},
		{"ok\n\n$$\n\\frac{\n$$", "line 3: formula:"},
		{"```mermaid\nflowchart LR\nA --> B\nsubgraph x\n```", "line 4: unsupported flowchart statement"},
		{"```mermaid\npie\n```", "line 2: unsupported diagram"},
		{"```mermaid\nsequenceDiagram\nloop x\n```", "line 3: unsupported sequence statement"},
		{"```mermaid\n```", "line 2: empty diagram"},
		{"a\n\n![x](https://a.com/b.png)", "line 3: image https://a.com/b.png: remote images"},
		{"![x](missing.png)", "no such file"},
		{"![x](tour.md)", "not an image"},
		{"| a | b |\n|---|---|\n| 1 | `x|y` |", "line 3: this row has more cells"},
		{"[x](javascript:alert(1))", "cannot use javascript:"},
		{"a <script>alert(1)</script>", "unsupported HTML tag <script>"},
		{"x\n\n<script>\nalert(1)\n</script>", "line 3: unsupported HTML tag <script>"},
		{"List<String> x", "unsupported HTML tag <String>"},
		{"<div onclick=\"x\">\n</div>", `attribute "onclick" is not supported`},
		{"<details>\n<summary>a</summary>\n\ntext", "line 1: <details> is never closed"},
		{"text\n\n</details>", "line 3: </details> does not match"},
		{"- <details>\n\nx\n\n</details>", "never closed here"},
	} {
		_, err := Compile([]byte(tc.source), Options{Dir: "../../testdata"})
		var problems Problems
		if !errors.As(err, &problems) {
			t.Errorf("%q: want a problem, got %v", tc.source, err)
		} else if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q:\n got %v\nwant %s", tc.source, err, tc.want)
		}
	}
}

func doubling(n int) string {
	lines := []string{"f0(x) = x"}
	for i := 1; i <= n; i++ {
		lines = append(lines, fmt.Sprintf("f%d(x) = f%d(x) + f%d(x)", i, i-1, i-1))
	}
	return strings.Join(lines, "\n")
}

func TestAllProblemsAreReported(t *testing.T) {
	_, err := Compile([]byte("![x](https://a/b.png)\n\n<foo>\n\n"+live("a = b\nc = d", "")), Options{})
	for _, want := range []string{"line 1:", "line 3:", "line 6:", "line 7:"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %s in %v", want, err)
		}
	}
}

// Only prose binds; everything that quotes syntax stays as written.
func TestPlainText(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"Vue: {{ name }} and ${{ x }}", "Vue: {{ name }} and ${{ x }}"},
		{live("a = 1", "`{{a}}` \\{{a}} {{a}}"), "{{a}} {{a}} 1"},
		{live("a = 1", "```\n{{a}}\n```"), "{{a}}"},
		{live("a = 1", "    {{a}}"), "{{a}}"},
		{"````md\n```live\nnot parsed\n```\n````", "```live\nnot parsed\n```"},
		{"costs $5 and $10, US$3/US$4, \\$x\\$", "costs $5 and $10, US$3/US$4, $x$"},
		{live("a = 1", "${{a}} and ${{a}}"), "$1 and $1"},
		{"中文\n换行", "中文换行"},
		{"<!-- hidden -->\n\nshown", "shown"},
		{"| a | b |\n|---|---|\n| 1 | `x\\|y` |\n| 2 |", "a\nb\n\n\n\n\n1\nx|y\n\n\n2"},
		{"2 * 3 * 4", "2 * 3 * 4"},
	} {
		if got := strings.TrimSpace(visible(compileText(t, tc.source).HTML)); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.source, got, tc.want)
		}
	}
}

func TestMarkup(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"**注意：**请看", "<strong>注意：</strong>请看"},
		{"是**“引号”**的", "<strong>“引号”</strong>的"},
		{"a**b**c *d*", "a<strong>b</strong>c <em>d</em>"},
		{"***x***", "<em><strong>x</strong></em>"},
		{"$x$", "<math"},
		{"$`x`$", "<math"},
		{"```math\nx\n```", `display="block"`},
		{"text\n$$\nx\n$$\nmore", "</div>\n<p>more</p>"},
		{"> [!NOTE] My *title*\n> text", `<div class="callout-title">My <em>title</em>`},
		{"> [!TIP]\n> one\n>\n> - two", "<li>two</li>"},
		{"# A B\n\n## A B\n\n## 第二 节！", `<h2 id="第二-节">`},
		{"# A B\n\n## A B", `<h2 id="a-b-1">`},
		{"# livedoc-source", `<h1 id="livedoc-source-1"`},
		{"![图](pixel.svg \"题\")", `<figure><img src="data:image/svg+xml;base64,`},
		{"a<br>b <kbd>K</kbd>", "a<br>b <kbd>K</kbd>"},
		{"| a |\n|---|\n| b |", `<div class="table-scroll" tabindex="0"><table>`},
		{live("input a = 1", "# T {{a}}"), `<h1 id="t-1" data-title="">`},
	} {
		if html := body(compileText(t, tc.source).HTML); !strings.Contains(html, tc.want) {
			t.Errorf("%q: missing %q in\n%s", tc.source, tc.want, html)
		}
	}
}

func TestTabs(t *testing.T) {
	fold := func(name, open, title string) string {
		return "<details" + name + open + ">\n<summary>" + title + "</summary>\n\n" + title + "\n\n</details>\n"
	}
	html := body(compileText(t, fold(` name="a"`, "", "1")+"\n"+fold(` name="a"`, " open", "2")+fold(` name="b"`, "", "3")+fold("", "", "4")).HTML)
	if strings.Count(html, `<div class="tabs">`) != 1 || strings.Count(html, " open>") != 1 || !strings.Contains(html, `<details name="a" open>`+"\n<summary>2") {
		t.Errorf("tabs are wrong:\n%s", html)
	}
	if strings.Count(html, "<div") != strings.Count(html, "</div>") {
		t.Errorf("unbalanced:\n%s", html)
	}
}

func TestWarnings(t *testing.T) {
	for source, want := range map[string]string{
		"[x](#nowhere)":              "line 1: no heading matches the link #nowhere",
		"a\n\n```go\nx":              "line 3: this code fence is never closed",
		"> [!INFO]\n> x":             "line 1: unknown callout",
		"<div>\n**x**\n</div>":       "line 2: text directly under an HTML tag",
		"# 标题\n\n[x](#标题) [y](#top)": "",
	} {
		if got := compileText(t, source).Warnings.Error(); got != want && (want == "" || !strings.Contains(got, want)) {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

func TestExtractIsLossless(t *testing.T) {
	for _, source := range []string{
		"\ufeff# T\r\n\r\ntext\r\n",
		"no newline at end",
		"x\n\n```html\n</script><!-- <script id=\"livedoc-source\">\n```\n\u2028 {{css}} \x00 😀\n\n",
		"tab\there  \n\n\n",
	} {
		page := compileText(t, source).HTML
		got, err := Extract([]byte(page))
		if err != nil || string(got) != source {
			t.Errorf("got %q (%v), want %q", got, err, source)
		}
		if strings.Count(page, "</script>") != 2 {
			t.Errorf("%q broke out of its script element", source)
		}
	}
	for page, want := range map[string]string{
		"<html></html>":                            "not a LiveDoc page",
		`<script id="livedoc-source">"abc`:         "cut off",
		`<script id="livedoc-source">abc</script>`: "damaged",
	} {
		if _, err := Extract([]byte(page)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v", page, err)
		}
	}
}

func TestPageIsSelfContained(t *testing.T) {
	source, err := os.ReadFile("../../testdata/tour.md")
	if err != nil {
		t.Fatal(err)
	}
	page := compileText(t, string(source)).HTML
	if found := regexp.MustCompile(`(?:src|href)="(?:https?:|//|\.)[^"]*"|url\((?:https?:|//)`).FindString(page); found != "" {
		t.Errorf("page loads %s", found)
	}
	if again := compileText(t, string(source)).HTML; again != page {
		t.Error("the same source gave two different pages")
	}
}

var exampleRE = regexp.MustCompile("(?ms)^````markdown\n(.*?)^````$")

// The examples, and every complete document quoted in the docs, must work.
func TestDocumentedExamples(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.md")
	if len(files) == 0 {
		t.Fatal("no examples")
	}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if result := compileText(t, string(source)); len(result.Warnings) > 0 {
			t.Errorf("%s: %v", file, result.Warnings)
		}
	}
	for _, file := range []string{"../../README.md", "../../skill/SKILL.md"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		examples := exampleRE.FindAllSubmatch(source, -1)
		if len(examples) == 0 {
			t.Errorf("%s has no ````markdown example", file)
		}
		for _, example := range examples {
			compileText(t, string(example[1]))
		}
	}
}
