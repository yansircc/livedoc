package livedoc

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type compiler struct {
	source   []byte
	opts     Options
	engine   *engine
	language string

	markdown   goldmark.Markdown
	document   ast.Node
	live       bool // the document has a live block
	lineStarts []int

	blocks   [][]sourceLine
	panels   []*piece // controls of each live block, filled after evaluation
	bindings []*binding
	values   []string
	program  string

	title       *ast.Heading
	headings    []heading
	links       []anchorLink
	formulas    []formula
	highlighted bool

	problems Problems
	warnings Problems
}

type heading struct {
	node *ast.Heading
	id   string
}

type anchorLink struct {
	id   string
	line int
}

type formula struct {
	tex  string
	line int
}

func (c *compiler) fail(line int, format string, args ...any) {
	c.problems = append(c.problems, Problem{line, fmt.Sprintf(format, args...)})
}

func (c *compiler) warn(line int, format string, args ...any) {
	c.warnings = append(c.warnings, Problem{line, fmt.Sprintf(format, args...)})
}

func (c *compiler) lineAt(offset int) int {
	if c.lineStarts == nil {
		c.lineStarts = []int{0}
		for i, b := range c.source {
			if b == '\n' {
				c.lineStarts = append(c.lineStarts, i+1)
			}
		}
	}
	return sort.SearchInts(c.lineStarts, offset+1)
}

// resolve parses the document and replaces every node that plain Markdown
// rendering does not cover. Afterwards the tree holds only standard nodes,
// finished markup, and bindings with known values.
func (c *compiler) resolve() error {
	c.parse(false)
	if c.hasLiveBlock() {
		c.parse(true)
	}

	// Collect first: resolving replaces nodes while the tree is walked.
	var nodes []ast.Node
	_ = ast.Walk(c.document, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			nodes = append(nodes, n)
		}
		return ast.WalkContinue, nil
	})
	for _, n := range nodes {
		if n.HasChildren() {
			c.resolveHTML(n)
		}
	}
	for _, n := range nodes {
		if err := c.resolveNode(n); err != nil {
			return err
		}
	}
	if err := c.evaluate(); err != nil {
		return err
	}
	if len(c.problems) > 0 {
		return c.problems.sorted()
	}
	c.nameHeadings()
	return nil
}

func (c *compiler) parse(live bool) {
	c.live = live
	c.markdown = newMarkdown(live, c.lineAt)
	c.document = c.markdown.Parser().Parse(text.NewReader(c.source), parser.WithContext(parser.NewContext()))
}

func (c *compiler) hasLiveBlock() bool {
	found := false
	_ = ast.Walk(c.document, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if block, ok := n.(*ast.FencedCodeBlock); ok && fenceLanguage(block, c.source) == "live" {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

func (c *compiler) resolveNode(node ast.Node) error {
	switch n := node.(type) {
	case *binding:
		if n.index < 0 {
			c.fail(n.line, "{{ is never closed on this line; write \\{{ for plain braces")
			return nil
		}
		c.addBinding(n)
	case *mathInline:
		html, err := c.formula(n.tex, n.line, n.display)
		if err != nil {
			return err
		}
		n.Parent().ReplaceChild(n.Parent(), n, newMarkup(html))
	case *mathBlock:
		if !n.closed {
			c.fail(n.line, "$$ is never closed")
			return nil
		}
		return c.replaceFormulaBlock(n, n.line)
	case *ast.FencedCodeBlock:
		return c.resolveFence(n)
	case *ast.Heading:
		if c.title == nil && n.Level == 1 {
			c.title = n
		}
		c.headings = append(c.headings, heading{node: n})
	case *ast.Blockquote:
		c.resolveCallout(n)
	case *ast.Image:
		c.resolveImage(n)
	case *ast.Link:
		c.checkLink(n, string(n.Destination))
	case *extast.TableHeader, *extast.TableRow:
		c.checkRow(n)
	case *extast.Table:
		parent := n.Parent()
		parent.InsertBefore(parent, n, newMarkupBlock(`<div class="table-scroll" tabindex="0">`))
		parent.InsertAfter(parent, n, newMarkupBlock("</div>\n"))
	}
	return nil
}

// checkRow reports cells beyond the header's columns, which Markdown drops.
func (c *compiler) checkRow(row ast.Node) {
	last := row.LastChild()
	if last == nil || last.Lines().Len() == 0 {
		return
	}
	end := last.Lines().At(last.Lines().Len() - 1).Stop
	if rest := firstLine(string(c.source[end:])); strings.Trim(rest, " \t|") != "" {
		c.fail(c.lineAt(end), "this row has more cells than the table has columns; write a | inside a cell as \\|")
	}
}

func (c *compiler) addBinding(b *binding) {
	b.index = len(c.bindings)
	c.bindings = append(c.bindings, b)
}

// ─── fences ─────────────────────────────────────────────────────────────

func fenceLanguage(n *ast.FencedCodeBlock, source []byte) string {
	return string(n.Language(source))
}

func (c *compiler) fenceLine(n *ast.FencedCodeBlock) int {
	if n.Info != nil {
		return c.lineAt(n.Info.Segment.Start)
	}
	if n.Lines().Len() > 0 {
		return c.lineAt(n.Lines().At(0).Start) - 1
	}
	return c.lineOf(n)
}

func (c *compiler) resolveFence(n *ast.FencedCodeBlock) error {
	line := c.fenceLine(n)
	lines := make([]sourceLine, n.Lines().Len())
	var body strings.Builder
	for i := range lines {
		segment := n.Lines().At(i)
		value := string(segment.Value(c.source))
		body.WriteString(value)
		lines[i] = sourceLine{line + 1 + i, strings.TrimSuffix(value, "\n")}
	}
	if !c.fenceClosed(line + len(lines) + 1) {
		c.warn(line, "this code fence is never closed; everything after it is code")
	}

	replace := func(html string) { n.Parent().ReplaceChild(n.Parent(), n, newMarkupBlock(html)) }
	switch language := fenceLanguage(n, c.source); language {
	case "live":
		panel := &piece{}
		c.blocks = append(c.blocks, lines)
		c.panels = append(c.panels, panel)
		n.Parent().ReplaceChild(n.Parent(), n, &markupBlock{pieces: []*piece{panel}})
	case "math":
		return c.replaceFormulaBlock(n, line+1)
	case "mermaid":
		html, offset, problem, err := c.engine.diagram(body.String())
		if err != nil {
			return err
		}
		if problem != "" {
			c.fail(line+1+offset, "%s", problem)
			return nil
		}
		replace(html + "\n")
	default:
		code, ok := highlight(body.String(), language)
		class := ""
		if ok {
			c.highlighted = true
			class = ` class="ch-chroma"`
		}
		replace(`<pre tabindex="0"><code` + class + `>` + code + "</code></pre>\n")
	}
	return nil
}

// fenceClosed looks at the line where the closing fence must be.
func (c *compiler) fenceClosed(line int) bool {
	c.lineAt(0)
	if line > len(c.lineStarts) {
		return false
	}
	rest := strings.TrimLeft(firstLine(string(c.source[c.lineStarts[line-1]:])), " \t>")
	return strings.HasPrefix(rest, "```") || strings.HasPrefix(rest, "~~~")
}

// ─── formulas ───────────────────────────────────────────────────────────

func (c *compiler) formula(tex string, line int, display bool) (string, error) {
	html, err := c.engine.formula(tex, display)
	if err != nil {
		c.fail(line, "formula: %v", err)
		return "", nil
	}
	c.formulas = append(c.formulas, formula{tex, line})
	return html, nil
}

func (c *compiler) replaceFormulaBlock(n ast.Node, line int) error {
	html, err := c.formula(string(n.Lines().Value(c.source)), line, true)
	n.Parent().ReplaceChild(n.Parent(), n, newMarkupBlock(`<div class="math-block" tabindex="0">`+html+"</div>\n"))
	return err
}

// ─── callouts ───────────────────────────────────────────────────────────

var calloutRE = regexp.MustCompile(`^\[!([A-Za-z]+)\][ \t]*`)

// resolveCallout turns > [!NOTE] into a callout: the quote's children move up
// between an opening and a closing tag.
func (c *compiler) resolveCallout(quote *ast.Blockquote) {
	first, ok := quote.FirstChild().(*ast.Paragraph)
	if !ok || first.Lines().Len() == 0 {
		return
	}
	segment := first.Lines().At(0)
	match := calloutRE.FindSubmatch(segment.Value(c.source))
	if match == nil {
		return
	}
	kind := strings.ToLower(string(match[1]))
	title, known := uiText[c.language].callouts[kind]
	if !known {
		c.warn(c.lineAt(segment.Start), "unknown callout [!%s]; use NOTE, TIP, IMPORTANT, WARNING, or CAUTION", match[1])
		return
	}

	// Drop the marker, then move what follows it on the same line into the title.
	markerEnd := segment.Start + len(match[0])
	heading := ast.NewTextBlock()
	for node := first.FirstChild(); node != nil; {
		next := node.NextSibling()
		lineEnds := false
		if t, ok := node.(*ast.Text); ok {
			lineEnds = t.SoftLineBreak() || t.HardLineBreak()
			if t.Segment.Start < markerEnd {
				t.Segment = t.Segment.WithStart(min(markerEnd, t.Segment.Stop))
			}
			if lineEnds {
				t.SetSoftLineBreak(false)
				t.SetHardLineBreak(false)
			}
			if t.Segment.Len() == 0 {
				first.RemoveChild(first, t)
				node = nil
			}
		}
		if node != nil {
			heading.AppendChild(heading, node)
		}
		if lineEnds {
			break
		}
		node = next
	}
	if !heading.HasChildren() {
		heading.AppendChild(heading, newMarkup(title))
	}
	if !first.HasChildren() {
		quote.RemoveChild(quote, first)
	}

	parent := quote.Parent()
	insert := func(n ast.Node) { parent.InsertBefore(parent, quote, n) }
	insert(newMarkupBlock(`<div class="callout ` + kind + `" role="note"><div class="callout-title">`))
	insert(heading)
	insert(newMarkupBlock("</div>\n"))
	for child := quote.FirstChild(); child != nil; child = quote.FirstChild() {
		insert(child)
	}
	parent.ReplaceChild(parent, quote, newMarkupBlock("</div>\n"))
}

// ─── links and images ───────────────────────────────────────────────────

func (c *compiler) checkLink(n ast.Node, destination string) {
	line := c.lineContaining(n, destination)
	if id, ok := strings.CutPrefix(destination, "#"); ok {
		if decoded, err := url.PathUnescape(id); err == nil {
			id = decoded
		}
		c.links = append(c.links, anchorLink{id, line})
		return
	}
	scheme, _, found := strings.Cut(strings.ToLower(destination), ":")
	if found && (scheme == "javascript" || scheme == "vbscript" || scheme == "data" || scheme == "file") {
		c.fail(line, "links cannot use %s: addresses", scheme)
	}
}

func (c *compiler) resolveImage(n *ast.Image) {
	destination := string(n.Destination)
	line := c.lineContaining(n, destination)
	_ = ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if b, ok := child.(*binding); ok && entering {
			c.fail(b.line, "an image description cannot contain {{ }}; put the value in the text beside it")
		}
		return ast.WalkContinue, nil
	})
	src, err := embedImage(destination, c.opts.Dir)
	if err != nil {
		c.fail(line, "image %s: %v", shorten(destination), err)
		return
	}
	img := fmt.Sprintf(`<img src="%s" alt="%s">`, stdhtml.EscapeString(src), stdhtml.EscapeString(c.plainText(n)))
	paragraph := n.Parent()
	if paragraph.Kind() != ast.KindParagraph || paragraph.ChildCount() != 1 {
		if len(n.Title) > 0 {
			img = strings.TrimSuffix(img, ">") + ` title="` + stdhtml.EscapeString(string(n.Title)) + `">`
		}
		paragraph.ReplaceChild(paragraph, n, newMarkup(img))
		return
	}
	// An image on its own is a figure; its title is the caption.
	figure := "<figure>" + img
	if len(n.Title) > 0 {
		figure += "<figcaption>" + stdhtml.EscapeString(string(n.Title)) + "</figcaption>"
	}
	paragraph.Parent().ReplaceChild(paragraph.Parent(), paragraph, newMarkupBlock(figure+"</figure>\n"))
}

func shorten(s string) string {
	if len(s) > 80 {
		return strings.ToValidUTF8(s[:80], "") + "…"
	}
	return s
}

// ─── evaluation ─────────────────────────────────────────────────────────

func (c *compiler) evaluate() error {
	if !c.live {
		return nil
	}
	result, err := c.engine.compileLive(c.blocks, c.bindings)
	if err != nil {
		return err
	}
	for _, e := range result.Errors {
		c.fail(e.Line, "%s", e.Message)
	}
	if len(result.Errors) > 0 {
		return nil
	}
	c.program, c.values = result.Program, result.Values
	for i, controls := range result.Controls {
		if controls != "" {
			c.panels[i].html = `<fieldset class="live-inputs" disabled>` + controls +
				`<noscript>` + uiText[c.language].noScript + `</noscript></fieldset>` + "\n"
		}
	}
	return c.checkFormulaBraces()
}

var formulaBindingRE = regexp.MustCompile(`\{\{\s*([\p{L}_][\p{L}\p{N}_]*)\s*(?::[^{}]*)?\}\}`)

// A defined name in double braces inside TeX is almost certainly meant as a
// binding, which formulas do not have. Say so instead of showing the name.
func (c *compiler) checkFormulaBraces() error {
	names, err := programNames(c.program)
	if err != nil {
		return err
	}
	for _, f := range c.formulas {
		for _, match := range formulaBindingRE.FindAllStringSubmatch(f.tex, -1) {
			if names[match[1]] {
				c.fail(f.line, "formulas cannot contain %s; show the value in the text, or write { {%s} } for a TeX group", match[0], match[1])
			}
		}
	}
	return nil
}

func (c *compiler) bindingHTML(b *binding) string {
	return `<span class="live" data-live="` + strconv.Itoa(b.index) + `">` + stdhtml.EscapeString(c.values[b.index]) + "</span>"
}

// ─── headings ───────────────────────────────────────────────────────────

// nameHeadings gives every heading a GitHub-style id and checks in-page links.
func (c *compiler) nameHeadings() {
	used := map[string]bool{"": true}
	for id := range reservedIDs {
		used[id] = true
	}
	for i := range c.headings {
		h := &c.headings[i]
		base := slug(c.plainText(h.node))
		h.id = base
		for n := 1; used[h.id]; n++ {
			h.id = strings.TrimPrefix(fmt.Sprintf("%s-%d", base, n), "-")
		}
		used[h.id] = true
		h.node.SetAttributeString("id", []byte(h.id))
	}
	if c.title != nil {
		c.title.SetAttributeString("data-title", []byte(""))
	}
	for _, link := range c.links {
		if link.id != "" && link.id != "top" && (!used[link.id] || reservedIDs[link.id]) {
			c.warn(link.line, "no heading matches the link #%s", link.id)
		}
	}
}

func slug(s string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), r == '-', r == '_':
			out.WriteRune(r)
		case r == ' ':
			out.WriteByte('-')
		}
	}
	return out.String()
}

// plainText is what a reader sees of a node's inline content.
func (c *compiler) plainText(n ast.Node) string {
	var out strings.Builder
	_ = ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := child.(type) {
		case *ast.Text:
			out.Write(unescapeMarkdown(t.Segment.Value(c.source)))
			if t.SoftLineBreak() || t.HardLineBreak() {
				out.WriteByte(' ')
			}
		case *ast.String:
			out.Write(t.Value)
		case *ast.AutoLink:
			out.Write(t.Label(c.source))
		case *binding:
			out.WriteString(c.values[t.index])
		}
		return ast.WalkContinue, nil
	})
	return out.String()
}

var escapedRE = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

func unescapeMarkdown(s []byte) []byte {
	return []byte(stdhtml.UnescapeString(string(escapedRE.ReplaceAll(s, []byte("$1")))))
}

// ─── positions ──────────────────────────────────────────────────────────

// lineOf returns the first source line of a node or of its nearest ancestor.
func (c *compiler) lineOf(n ast.Node) int {
	for ; n != nil; n = n.Parent() {
		if n.Type() != ast.TypeInline && n.Lines() != nil && n.Lines().Len() > 0 {
			return c.lineAt(n.Lines().At(0).Start)
		}
	}
	return 1
}

// lineContaining finds the line of an inline node by its address, which
// Markdown nodes do not record.
func (c *compiler) lineContaining(n ast.Node, address string) int {
	block := n
	for block != nil && (block.Type() == ast.TypeInline || block.Lines().Len() == 0) {
		block = block.Parent()
	}
	if block != nil && address != "" {
		for i := 0; i < block.Lines().Len(); i++ {
			segment := block.Lines().At(i)
			if bytes.Contains(segment.Value(c.source), []byte(address)) {
				return c.lineAt(segment.Start)
			}
		}
	}
	return c.lineOf(n)
}
