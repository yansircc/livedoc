package livedoc

import (
	"fmt"
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// The HTML an author may mix into Markdown: what Markdown itself has no mark
// for. Everything else is an error, never silently dropped.
var htmlTags = map[string]struct {
	attributes string // space separated
	block      bool   // only on lines of its own
	void       bool
}{
	"details": {attributes: "name open", block: true},
	"summary": {block: true},
	"div":     {block: true},
	"p":       {block: true},
	"br":      {void: true},
	"hr":      {void: true, block: true},
	"abbr":    {attributes: "title"},
	"kbd":     {}, "sub": {}, "sup": {}, "mark": {}, "small": {}, "u": {}, "s": {}, "del": {}, "ins": {},
	"b": {}, "strong": {}, "i": {}, "em": {}, "ruby": {}, "rt": {}, "rp": {}, "span": {},
}

var (
	tagRE       = regexp.MustCompile(`^<(/?)([A-Za-z][A-Za-z0-9-]*)((?:\s+[A-Za-z_:][\w:.-]*(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'=<>` + "`" + `]+))?)*)\s*/?>`)
	attributeRE = regexp.MustCompile(`([A-Za-z_:][\w:.-]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+)))?`)
	commentRE   = regexp.MustCompile(`^<!--(?s:.*?)-->`)
)

// htmlScope checks and rebuilds the raw HTML among the children of one node.
// Tags must close inside the node that opened them, so author HTML can never
// unbalance the page.
type htmlScope struct {
	c      *compiler
	open   []openTag
	events []foldEvent // what stands next to what, ignoring whitespace
}

type openTag struct {
	name  string
	line  int
	event int
}

type foldEvent struct {
	piece  *piece
	name   string // the details name attribute, on opening and closing tags
	opens  int    // index of the closing event, on an opening <details>
	isOpen bool   // the author wrote <details open>
}

// resolveHTML replaces the raw HTML children of parent.
func (c *compiler) resolveHTML(parent ast.Node) {
	scope := &htmlScope{c: c}
	for node := parent.FirstChild(); node != nil; {
		next := node.NextSibling()
		switch n := node.(type) {
		case *ast.HTMLBlock:
			raw, line := c.htmlBlockText(n)
			parent.ReplaceChild(parent, n, &markupBlock{pieces: scope.read(raw, line, true)})
		case *ast.RawHTML:
			raw := string(n.Segments.Value(c.source))
			parent.ReplaceChild(parent, n, &markup{pieces: scope.read(raw, c.lineAt(n.Segments.At(0).Start), false)})
		default:
			scope.events = append(scope.events, foldEvent{})
		}
		node = next
	}
	for _, tag := range scope.open {
		c.fail(tag.line, "<%s> is never closed here; put </%s> at the same nesting level", tag.name, tag.name)
	}
	scope.groupTabs()
}

func (c *compiler) htmlBlockText(n *ast.HTMLBlock) (string, int) {
	var raw strings.Builder
	line := 0
	add := func(start int, value []byte) {
		if line == 0 {
			line = c.lineAt(start)
		}
		raw.Write(value)
	}
	for i := 0; i < n.Lines().Len(); i++ {
		segment := n.Lines().At(i)
		add(segment.Start, segment.Value(c.source))
	}
	if n.HasClosure() {
		add(n.ClosureLine.Start, n.ClosureLine.Value(c.source))
	}
	return raw.String(), line
}

func (s *htmlScope) read(raw string, line int, block bool) []*piece {
	var pieces []*piece
	for raw != "" {
		if comment := commentRE.FindString(raw); comment != "" {
			line += strings.Count(comment, "\n")
			raw = raw[len(comment):]
			continue
		}
		if match := tagRE.FindStringSubmatch(raw); match != nil {
			p := &piece{}
			p.html = s.tag(match, line, block, p)
			pieces = append(pieces, p)
			line += strings.Count(match[0], "\n")
			raw = raw[len(match[0]):]
			continue
		}
		if raw[0] == '<' && len(raw) > 1 && strings.ContainsRune("!?/", rune(raw[1])) {
			s.c.fail(line, "unsupported HTML %q", firstLine(raw))
			return pieces
		}
		end := strings.IndexByte(raw[1:], '<') + 1
		if end == 0 {
			end = len(raw)
		}
		text := raw[:end]
		if strings.TrimSpace(text) != "" {
			s.events = append(s.events, foldEvent{})
			if block && !s.inside("summary") {
				s.c.warn(line+leadingLines(text), "text directly under an HTML tag is not read as Markdown; leave a blank line before it")
			}
		}
		pieces = append(pieces, s.c.htmlText(text, line)...)
		line += strings.Count(text, "\n")
		raw = raw[end:]
	}
	return pieces
}

func (s *htmlScope) inside(name string) bool {
	for _, tag := range s.open {
		if tag.name == name {
			return true
		}
	}
	return false
}

// htmlText escapes text inside an HTML block and finds its bindings.
func (c *compiler) htmlText(text string, line int) []*piece {
	var pieces []*piece
	plain := func(s string) {
		if s != "" {
			pieces = append(pieces, &piece{html: strings.ReplaceAll(s, "<", "&lt;")})
		}
	}
	for c.live {
		at := strings.Index(text, "{{")
		if at < 0 {
			break
		}
		if at > 0 && text[at-1] == '\\' {
			plain(text[:at-1] + "{{")
			text = text[at+2:]
			continue
		}
		line += strings.Count(text[:at], "\n")
		end := bindingEnd([]byte(text[at:]))
		if end < 0 {
			c.fail(line, "{{ is never closed on this line; write \\{{ for plain braces")
			return pieces
		}
		plain(text[:at])
		b := &binding{text: text[at+2 : at+end-2], line: line}
		c.addBinding(b)
		pieces = append(pieces, &piece{binding: b})
		text = text[at+end:]
	}
	plain(text)
	return pieces
}

func (s *htmlScope) tag(match []string, line int, block bool, p *piece) string {
	closing, name := match[1] == "/", strings.ToLower(match[2])
	rule, known := htmlTags[name]
	switch {
	case name == "img":
		s.c.fail(line, "write images as ![description](path)")
		return ""
	case name == "a":
		s.c.fail(line, "write links as [text](address)")
		return ""
	case !known:
		s.c.fail(line, "unsupported HTML tag <%s>; wrap it in backticks to show it as code, or write \\< for a plain <", match[2])
		return ""
	case rule.block && !block:
		s.c.fail(line, "put <%s> at the start of its own line", name)
		return ""
	}
	if closing {
		if rule.void {
			s.c.fail(line, "</%s> closes nothing", name)
			return ""
		}
		if len(s.open) == 0 || s.open[len(s.open)-1].name != name {
			s.c.fail(line, "</%s> does not match an open tag here", name)
			return ""
		}
		tag := s.open[len(s.open)-1]
		s.open = s.open[:len(s.open)-1]
		if name == "details" {
			s.events[tag.event].opens = len(s.events)
			s.events = append(s.events, foldEvent{piece: p, name: s.events[tag.event].name})
		} else {
			s.events = append(s.events, foldEvent{})
		}
		return "</" + name + ">"
	}

	event := foldEvent{piece: p}
	html := "<" + name
	for _, attribute := range attributeRE.FindAllStringSubmatch(match[3], -1) {
		key := strings.ToLower(attribute[1])
		if !containsWord(rule.attributes, key) {
			s.c.fail(line, "attribute %q is not supported on <%s>", attribute[1], name)
			continue
		}
		value := stdhtml.UnescapeString(attribute[2] + attribute[3] + attribute[4])
		switch {
		case key == "open": // decided per group below
			event.isOpen = true
		default:
			if key == "name" {
				event.name = value
			}
			html += fmt.Sprintf(` %s="%s"`, key, stdhtml.EscapeString(value))
		}
	}
	if event.isOpen {
		html += " open"
	}
	if name == "summary" && (len(s.open) == 0 || s.open[len(s.open)-1].name != "details") {
		s.c.fail(line, "<summary> belongs directly inside <details>")
	}
	if name != "details" {
		event = foldEvent{}
	}
	if !rule.void {
		s.open = append(s.open, openTag{name, line, len(s.events)})
	}
	s.events = append(s.events, event)
	return html + ">"
}

// groupTabs wraps runs of adjacent <details> that share a name, and leaves
// exactly one of them open. The browser already treats them as one group.
func (s *htmlScope) groupTabs() {
	for i := 0; i < len(s.events); i++ {
		first := s.events[i]
		if first.opens == 0 || first.name == "" {
			continue
		}
		group := []int{i}
		for next := first.opens + 1; next < len(s.events) && s.events[next].opens > 0 && s.events[next].name == first.name; next = s.events[next].opens + 1 {
			group = append(group, next)
		}
		if len(group) < 2 {
			continue
		}
		chosen := group[0]
		for _, at := range group {
			if s.events[at].isOpen {
				chosen = at
				break
			}
		}
		for _, at := range group {
			tag := strings.TrimSuffix(strings.TrimSuffix(s.events[at].piece.html, ">"), " open")
			if at == chosen {
				tag += " open"
			}
			s.events[at].piece.html = tag + ">"
		}
		last := s.events[group[len(group)-1]].opens
		s.events[i].piece.html = `<div class="tabs">` + s.events[i].piece.html
		s.events[last].piece.html += "</div>"
		i = last
	}
}

func containsWord(list, word string) bool {
	for _, item := range strings.Fields(list) {
		if item == word {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func leadingLines(s string) int {
	return strings.Count(s[:len(s)-len(strings.TrimLeft(s, " \t\n"))], "\n")
}
