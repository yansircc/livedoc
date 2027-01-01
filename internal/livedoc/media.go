package livedoc

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

var schemeRE = regexp.MustCompile(`^(?:[A-Za-z][A-Za-z0-9+.-]+:|//)`)

// embedImage returns a data: URL, so the page never fetches anything.
func embedImage(address, dir string) (string, error) {
	if strings.HasPrefix(address, "data:image/") {
		return address, nil
	}
	if address == "" {
		return "", errors.New("the path is empty")
	}
	if schemeRE.MatchString(address) {
		return "", errors.New("remote images would break offline reading; save the file next to the document and use its path")
	}
	path, err := url.PathUnescape(address)
	if err != nil {
		path = address
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, filepath.FromSlash(path))
	}
	body, err := os.ReadFile(path)
	if err != nil {
		var pathError *os.PathError
		if errors.As(err, &pathError) {
			err = pathError.Err
		}
		return "", err
	}
	kind := http.DetectContentType(body)
	switch extension := strings.ToLower(filepath.Ext(path)); {
	case extension == ".svg" && bytes.Contains(body, []byte("<svg")):
		kind = "image/svg+xml"
	case extension == ".avif" && len(body) > 12 && string(body[4:8]) == "ftyp":
		kind = "image/avif"
	}
	if !strings.HasPrefix(kind, "image/") {
		return "", errors.New("not an image file browsers can show")
	}
	return fmt.Sprintf("data:%s;base64,%s", kind, base64.StdEncoding.EncodeToString(body)), nil
}

var codeFormatter = chromahtml.New(
	chromahtml.WithClasses(true),
	chromahtml.ClassPrefix("ch-"),
	chromahtml.PreventSurroundingPre(true),
)

// highlight returns escaped code; ok tells whether it carries color classes.
func highlight(source, language string) (html string, ok bool) {
	lexer := lexers.Get(language)
	if language == "" || lexer == nil {
		return stdhtml.EscapeString(source), false
	}
	tokens, err := chroma.Coalesce(lexer).Tokenise(nil, source)
	if err != nil {
		return stdhtml.EscapeString(source), false
	}
	var buf bytes.Buffer
	if err := codeFormatter.Format(&buf, styles.Get("github"), tokens); err != nil {
		return stdhtml.EscapeString(source), false
	}
	return buf.String(), true
}

func highlightCSS() string {
	theme := func(name string) string {
		var buf bytes.Buffer
		_ = codeFormatter.WriteCSS(&buf, styles.Get(name))
		return buf.String()
	}
	return "@media print, (prefers-color-scheme: light) {\n" + theme("github") + "}\n" +
		"@media screen and (prefers-color-scheme: dark) {\n" + theme("monokai") + "}\n" +
		".ch-chroma, .ch-bg { background: none; }\n"
}
