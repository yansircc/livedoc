package livedoc

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	stdhtml "html"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

//go:embed page.html
var pageHTML string

//go:embed assets/*
var assets embed.FS

const (
	sourceID  = "livedoc-source"
	programID = "livedoc-program"
)

// reservedIDs belong to the page; no heading may take them.
var reservedIDs = map[string]bool{sourceID: true, programID: true}

// page renders the resolved document around the original source bytes.
func (c *compiler) page(original []byte) (string, error) {
	c.insertContents()
	c.markdown.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(nodeRenderer{c}, 100)))
	var body bytes.Buffer
	if err := c.markdown.Renderer().Render(&body, c.source, c.document); err != nil {
		return "", err
	}
	css, err := assets.ReadFile("assets/style.css")
	if err != nil {
		return "", err
	}
	reader, err := assets.ReadFile("assets/reader.js")
	if err != nil {
		return "", err
	}
	style := string(css)
	if c.highlighted {
		style += highlightCSS()
	}
	// json.Marshal escapes < > &, so neither slot can end its script element.
	source, err := json.Marshal(string(original))
	if err != nil {
		return "", err
	}
	program := ""
	if c.live {
		var safe bytes.Buffer
		json.HTMLEscape(&safe, []byte(c.program))
		program = `<script type="application/json" id="` + programID + `">` + safe.String() + "</script>\n"
	}
	labels := uiText[c.language]
	name := c.opts.Name
	if name == "" {
		name = "document.md"
	}
	// One pass: document text that looks like a slot is never filled again.
	return strings.NewReplacer(
		"{{language}}", c.language,
		"{{title}}", stdhtml.EscapeString(c.titleText(name)),
		"{{css}}", style,
		"{{source-label}}", labels.source,
		"{{download-label}}", labels.download,
		"{{close-label}}", labels.close,
		"{{source-name}}", stdhtml.EscapeString(name),
		"{{body}}", body.String(),
		"{{source}}", string(source),
		"{{program}}", program,
		"{{reader}}", string(reader),
	).Replace(pageHTML), nil
}

func (c *compiler) titleText(name string) string {
	if c.title != nil {
		if title := strings.TrimSpace(c.plainText(c.title)); title != "" {
			return title
		}
	}
	return strings.TrimSuffix(name, ".md")
}

// insertContents adds a folded table of contents below the title.
func (c *compiler) insertContents() {
	pieces := []*piece{{html: `<nav class="toc"><details><summary>` + uiText[c.language].contents + "</summary><ol>\n"}}
	entries := 0
	for _, h := range c.headings {
		if h.node == c.title || h.node.Level > 4 {
			continue
		}
		entries++
		level := string(rune('0' + h.node.Level))
		pieces = append(pieces, &piece{html: `<li class="toc-h` + level + `"><a href="#` + stdhtml.EscapeString(h.id) + `">`})
		pieces = append(pieces, c.contentsEntry(h.node)...)
		pieces = append(pieces, &piece{html: "</a></li>\n"})
	}
	if entries < 2 {
		return
	}
	pieces = append(pieces, &piece{html: "</ol></details></nav>\n"})
	nav := &markupBlock{pieces: pieces}
	if c.title != nil && c.title.Parent() == c.document {
		c.document.InsertAfter(c.document, c.title, nav)
	} else {
		c.document.InsertBefore(c.document, c.document.FirstChild(), nav)
	}
}

// contentsEntry keeps a heading's text, formulas, and live values.
func (c *compiler) contentsEntry(n ast.Node) []*piece {
	var pieces []*piece
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		switch t := child.(type) {
		case *binding:
			pieces = append(pieces, &piece{binding: t})
		case *markup:
			pieces = append(pieces, t.pieces...)
		default:
			if child.HasChildren() {
				pieces = append(pieces, c.contentsEntry(child)...)
				continue
			}
			pieces = append(pieces, &piece{html: stdhtml.EscapeString(c.plainText(child))})
		}
	}
	return pieces
}

// nodeRenderer writes the nodes resolve.go left in the tree.
type nodeRenderer struct{ c *compiler }

func (r nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	pieces := func(w util.BufWriter, pieces []*piece) {
		for _, p := range pieces {
			if p.binding != nil {
				_, _ = w.WriteString(r.c.bindingHTML(p.binding))
			} else {
				_, _ = w.WriteString(p.html)
			}
		}
	}
	reg.Register(kindBinding, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(r.c.bindingHTML(n.(*binding)))
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(kindMarkup, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			pieces(w, n.(*markup).pieces)
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(kindMarkupBox, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			pieces(w, n.(*markupBlock).pieces)
		}
		return ast.WalkSkipChildren, nil
	})
}

func programNames(program string) (map[string]bool, error) {
	var parsed struct {
		Inputs []struct{ Name string }
		Defs   map[string]json.RawMessage
	}
	if err := json.Unmarshal([]byte(program), &parsed); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, input := range parsed.Inputs {
		names[input.Name] = true
	}
	for name := range parsed.Defs {
		names[name] = true
	}
	return names, nil
}

// ─── extraction ─────────────────────────────────────────────────────────

var sourceSlotRE = regexp.MustCompile(`<script\b[^>]*\bid=["']?` + sourceID + `["']?[^>]*>`)

// Extract returns the Markdown a LiveDoc page carries, byte for byte.
func Extract(html []byte) ([]byte, error) {
	slot := sourceSlotRE.FindIndex(html)
	if slot == nil {
		return nil, errors.New("not a LiveDoc page: it carries no Markdown source")
	}
	body := html[slot[1]:]
	end := bytes.Index(body, []byte("</script>"))
	if end < 0 {
		return nil, errors.New("the page is cut off inside its Markdown source")
	}
	var source string
	if err := json.Unmarshal(body[:end], &source); err != nil {
		return nil, errors.New("the Markdown source inside the page is damaged")
	}
	return []byte(source), nil
}

// ─── page language ──────────────────────────────────────────────────────

type labels struct {
	contents, source, download, close, noScript string
	callouts                                    map[string]string
}

var uiText = map[string]labels{
	"zh-CN": {"目录", "原稿", "下载 Markdown", "关闭", "此处未运行脚本，正文按以上默认值计算。",
		map[string]string{"note": "说明", "tip": "提示", "important": "重要", "warning": "注意", "caution": "警告"}},
	"en": {"Contents", "Source", "Download Markdown", "Close", "Scripts are off here; the text uses the default values above.",
		map[string]string{"note": "Note", "tip": "Tip", "important": "Important", "warning": "Warning", "caution": "Caution"}},
}

func detectLanguage(source []byte) string {
	for _, r := range string(source) {
		if unicode.Is(unicode.Han, r) {
			return "zh-CN"
		}
	}
	return "en"
}
