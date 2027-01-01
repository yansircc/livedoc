package livedoc

import (
	"bytes"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var (
	kindBinding   = ast.NewNodeKind("LiveDocBinding")
	kindMath      = ast.NewNodeKind("LiveDocMath")
	kindMathBlock = ast.NewNodeKind("LiveDocMathBlock")
	kindMarkup    = ast.NewNodeKind("LiveDocMarkup")
	kindMarkupBox = ast.NewNodeKind("LiveDocMarkupBlock")
)

// binding is a {{ expression }} in prose.
type binding struct {
	ast.BaseInline
	text  string
	line  int
	index int
}

func (n *binding) Kind() ast.NodeKind            { return kindBinding }
func (n *binding) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// mathInline is $…$ or $$…$$ inside a paragraph.
type mathInline struct {
	ast.BaseInline
	tex     string
	line    int
	display bool
}

func (n *mathInline) Kind() ast.NodeKind            { return kindMath }
func (n *mathInline) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// mathBlock is $$ … $$ on lines of its own.
type mathBlock struct {
	ast.BaseBlock
	line   int
	closed bool
}

func (n *mathBlock) Kind() ast.NodeKind            { return kindMathBlock }
func (n *mathBlock) IsRaw() bool                   { return true }
func (n *mathBlock) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// piece is finished HTML, or a binding whose value is known after evaluation.
type piece struct {
	html    string
	binding *binding
}

// markup and markupBlock stand where a resolved node stood.
type markup struct {
	ast.BaseInline
	pieces []*piece
}

func (n *markup) Kind() ast.NodeKind            { return kindMarkup }
func (n *markup) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type markupBlock struct {
	ast.BaseBlock
	pieces []*piece
}

func (n *markupBlock) Kind() ast.NodeKind            { return kindMarkupBox }
func (n *markupBlock) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

func newMarkup(html string) *markup           { return &markup{pieces: []*piece{{html: html}}} }
func newMarkupBlock(html string) *markupBlock { return &markupBlock{pieces: []*piece{{html: html}}} }

// newMarkdown is standard Markdown plus formulas. {{ }} is only syntax in a
// document that has a live block; elsewhere it is ordinary text.
func newMarkdown(live bool, lineAt func(int) int) goldmark.Markdown {
	inline := []util.PrioritizedValue{
		util.Prioritized(cjkEmphasis{}, 450),
		util.Prioritized(mathInlineParser{lineAt}, 150),
	}
	if live {
		inline = append(inline, util.Prioritized(bindingParser{lineAt}, 150))
	}
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Footnote,
			extension.DefinitionList,
			extension.NewCJK(extension.WithEastAsianLineBreaks()),
		),
		goldmark.WithParserOptions(
			parser.WithBlockParsers(util.Prioritized(mathBlockParser{lineAt}, 650)),
			parser.WithInlineParsers(inline...),
		),
	)
}

// ─── {{ }} ──────────────────────────────────────────────────────────────

type bindingParser struct{ lineAt func(int) int }

func (bindingParser) Trigger() []byte { return []byte{'{'} }

func (p bindingParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, segment := block.PeekLine()
	if !bytes.HasPrefix(line, []byte("{{")) {
		return nil
	}
	n := &binding{line: p.lineAt(segment.Start)}
	end := bindingEnd(line)
	if end < 0 { // reported by the expression parser, which sees no closing }}
		end = len(bytes.TrimRight(line, "\n"))
		n.text = string(line[2:end])
		block.Advance(end)
		n.index = -1
		return n
	}
	n.text = string(line[2 : end-2])
	block.Advance(end)
	return n
}

// bindingEnd returns the length of the {{ … }} at the start of s, or -1. Text
// in quotes may contain braces and bindings of its own.
func bindingEnd(s []byte) int {
	type state struct{ quoted bool }
	stack := []state{{false}}
	for i := 2; i < len(s) && s[i] != '\n'; {
		top := &stack[len(stack)-1]
		switch {
		case top.quoted && s[i] == '\\':
			i += 2
		case s[i] == '"':
			if top.quoted {
				stack = stack[:len(stack)-1]
			} else {
				stack = append(stack, state{true})
			}
			i++
		case top.quoted && bytes.HasPrefix(s[i:], []byte("{{")):
			stack = append(stack, state{false})
			i += 2
		case !top.quoted && bytes.HasPrefix(s[i:], []byte("}}")):
			stack = stack[:len(stack)-1]
			i += 2
			if len(stack) == 0 {
				return i
			}
		default:
			i++
		}
	}
	return -1
}

// ─── formulas ───────────────────────────────────────────────────────────

type mathInlineParser struct{ lineAt func(int) int }

func (mathInlineParser) Trigger() []byte { return []byte{'$'} }

// A dollar sign opens a formula only when it cannot be currency: nothing
// word-like before it, no space inside either end, and no letter, digit, or
// binding right after it.
func (p mathInlineParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, segment := block.PeekLine()
	fence := 1
	if bytes.HasPrefix(line, []byte("$$")) {
		fence = 2
	}
	if before := block.PrecendingCharacter(); before < utf8.RuneSelf && (unicode.IsLetter(before) || unicode.IsDigit(before) || before == '$') {
		return nil
	}
	body := line[fence:]
	if fence == 1 && len(body) > 1 && body[0] == '`' { // GitHub's $`…`$
		if end := bytes.Index(body[1:], []byte("`$")); end >= 0 {
			block.Advance(end + 4)
			return &mathInline{tex: string(body[1 : end+1]), line: p.lineAt(segment.Start)}
		}
	}
	if len(body) == 0 || util.IsSpace(body[0]) && fence == 1 {
		return nil
	}
	for i := 0; i < len(body); i++ {
		if body[i] == '\\' {
			i++
			continue
		}
		if body[i] != '$' {
			continue
		}
		if fence == 2 {
			if !bytes.HasPrefix(body[i:], []byte("$$")) {
				return nil
			}
		} else {
			if i == 0 || util.IsSpace(body[i-1]) {
				return nil
			}
			rest := body[i+1:]
			next, _ := utf8.DecodeRune(rest)
			if next < utf8.RuneSelf && (unicode.IsLetter(next) || unicode.IsDigit(next)) || bytes.HasPrefix(rest, []byte("{{")) {
				return nil
			}
		}
		block.Advance(fence + i + fence)
		return &mathInline{tex: string(body[:i]), line: p.lineAt(segment.Start), display: fence == 2}
	}
	return nil
}

type mathBlockParser struct{ lineAt func(int) int }

func (mathBlockParser) Trigger() []byte { return []byte{'$'} }

func (p mathBlockParser) Open(_ ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	pos := pc.BlockOffset()
	if pos < 0 || !bytes.HasPrefix(line[pos:], []byte("$$")) {
		return nil, parser.NoChildren
	}
	first := bytes.TrimRight(line[pos+2:], " \t\n")
	if bytes.Contains(first, []byte("$$")) && !bytes.HasSuffix(first, []byte("$$")) {
		return nil, parser.NoChildren // $$a$$ followed by prose is inline
	}
	node := &mathBlock{line: p.lineAt(segment.Start)}
	start := segment.Start - segment.Padding + pos + 2
	if bytes.HasSuffix(first, []byte("$$")) {
		node.closed = true
		first = first[:len(first)-2]
	}
	if len(first) > 0 {
		node.Lines().Append(text.NewSegment(start, start+len(first)))
	}
	reader.Advance(segment.Len() - 1)
	return node, parser.NoChildren
}

func (mathBlockParser) Continue(n ast.Node, reader text.Reader, _ parser.Context) parser.State {
	node := n.(*mathBlock)
	if node.closed {
		return parser.Close
	}
	line, segment := reader.PeekLine()
	trimmed := bytes.TrimRight(line, " \t\n")
	if bytes.HasSuffix(trimmed, []byte("$$")) {
		node.closed = true
		segment = segment.WithStop(segment.Start + max(0, len(trimmed)-2-segment.Padding))
	}
	node.Lines().Append(segment)
	reader.Advance(len(line) - 1)
	return parser.Continue | parser.NoChildren
}

func (mathBlockParser) Close(ast.Node, text.Reader, parser.Context) {}
func (mathBlockParser) CanInterruptParagraph() bool                 { return true }
func (mathBlockParser) CanAcceptIndentedLine() bool                 { return false }

// ─── emphasis next to Chinese and Japanese ──────────────────────────────

// cjkEmphasis is CommonMark's * rule with one change: CJK text has no spaces,
// so a CJK character beside a delimiter counts as a word boundary. Without it
// **注意：**请 shows its asterisks.
type cjkEmphasis struct{}

func (cjkEmphasis) Trigger() []byte { return []byte{'*'} }

func (e cjkEmphasis) Parse(_ ast.Node, block text.Reader, pc parser.Context) ast.Node {
	before := block.PrecendingCharacter()
	line, segment := block.PeekLine()
	node := parser.ScanDelimiter(line, before, 1, e)
	if node == nil {
		return nil
	}
	after := ' '
	if node.OriginalLength < len(line) {
		after, _ = utf8.DecodeRune(line[node.OriginalLength:])
	}
	node.CanOpen = flanks(after, before)
	node.CanClose = flanks(before, after)
	node.Segment = segment.WithStop(segment.Start + node.OriginalLength)
	block.Advance(node.OriginalLength)
	pc.PushDelimiter(node)
	return node
}

func (cjkEmphasis) IsDelimiter(b byte) bool { return b == '*' }
func (cjkEmphasis) CanOpenCloser(opener, closer *parser.Delimiter) bool {
	return opener.Char == closer.Char
}
func (cjkEmphasis) OnMatch(consumes int) ast.Node { return ast.NewEmphasis(consumes) }

// flanks reports whether a delimiter run attaches to the text on its inner side.
func flanks(inner, outer rune) bool {
	if unicode.IsSpace(inner) {
		return false
	}
	if !isPunctuation(inner) || isCJK(inner) {
		return true
	}
	return unicode.IsSpace(outer) || isPunctuation(outer) || isCJK(outer)
}

func isPunctuation(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

func isCJK(r rune) bool {
	return r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef ||
		unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
