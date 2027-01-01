// Package html is the HTML renderer. It loads the embedded template shell plus
// Vite-built runtime packs and substitutes source + derived render data slots.
//
// The browser dispatch lives in template/src/packs/core.js. This Go side owns
// source-preserving compaction and derived render artifacts such as precompiled
// Markdown.
package html

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"regexp"
	"strings"

	_ "embed"

	"github.com/yansir/llm-report-html/internal/runtimejs"
)

//go:embed template.html
var templateHTML string

//go:embed assets/*
var runtimeAssets embed.FS

const (
	dataMarker    = "__REPORT_DATA__"
	renderMarker  = "__REPORT_RENDER_DATA__"
	nameMarker    = "__REPORT_JSON_NAME__"
	cssMarker     = "__REPORT_CSS__"
	runtimeMarker = "__REPORT_RUNTIME__"
)

// Slot ids are the contract between rendered HTML and `extract`.
const (
	DataSlotID      = "report-data"
	ModulesSlotID   = "report-modules"
	OperatorsSlotID = "report-operators"
)

type Options struct {
	// SourceName is the file name offered when a reader downloads the JSON.
	SourceName string
	Operators  runtimejs.Bundle
}

func Render(rawDocJSON []byte) (string, error) {
	return RenderWithOptions(rawDocJSON, Options{})
}

func RenderWithOptions(rawDocJSON []byte, opts Options) (string, error) {
	for _, marker := range []string{dataMarker, renderMarker, nameMarker, cssMarker, runtimeMarker} {
		if !strings.Contains(templateHTML, marker) {
			return "", fmt.Errorf("template marker %s missing — rebuild template", marker)
		}
	}
	if opts.SourceName == "" {
		opts.SourceName = "report.json"
	}

	renderData, err := PrepareRenderData(rawDocJSON)
	if err != nil {
		return "", err
	}
	features, err := AnalyzeFeatures(rawDocJSON)
	if err != nil {
		return "", err
	}
	css, scripts, err := runtimeFor(features, opts.Operators)
	if err != nil {
		return "", err
	}

	// One pass over the template: report content that happens to contain a
	// marker string is never substituted again.
	return strings.NewReplacer(
		dataMarker, escapeJSONForScript(compactJSON(rawDocJSON)),
		renderMarker, escapeJSONForScript(renderData),
		nameMarker, stdhtml.EscapeString(opts.SourceName),
		cssMarker, css,
		runtimeMarker, scripts,
	).Replace(templateHTML), nil
}

func runtimeFor(features Features, operators runtimejs.Bundle) (string, string, error) {
	css, err := readAsset("assets/core.css")
	if err != nil {
		return "", "", err
	}
	if hasFeature(features.Surfaces, "code") {
		css += "\n" + codeHighlightCSS()
	}
	packs := make([]string, 0, 2+len(features.DiagramKinds))
	if features.Reactive {
		packs = append(packs, "reactive")
	}
	needsDagre := false
	for _, kind := range features.DiagramKinds {
		if isDagreDiagram(kind) {
			needsDagre = true
			continue
		}
		packs = append(packs, "diagram-"+kind)
	}
	if needsDagre {
		packs = append(packs, "diagram-dagre")
	}
	packs = append(packs, "core")

	var scripts strings.Builder
	if len(operators.Modules) > 0 {
		records, err := json.Marshal(operators.Modules)
		if err != nil {
			return "", "", err
		}
		fmt.Fprintf(&scripts, "  <script type=\"application/json\" id=\"%s\">%s</script>\n", ModulesSlotID, records)
		// Verbatim: module records are byte offsets into this element.
		fmt.Fprintf(&scripts, "  <script id=\"%s\">%s</script>\n", OperatorsSlotID, operators.Script)
	}
	for _, pack := range packs {
		js, err := readAsset("assets/" + pack + ".js")
		if err != nil {
			return "", "", err
		}
		scripts.WriteString("  <script>")
		scripts.WriteString(js)
		scripts.WriteString("</script>\n")
	}
	return css, strings.TrimRight(scripts.String(), "\n"), nil
}

func hasFeature(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func isDagreDiagram(kind string) bool {
	switch kind {
	case "er", "flow", "state", "tree":
		return true
	default:
		return false
	}
}

func readAsset(path string) (string, error) {
	body, err := runtimeAssets.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func compactJSON(raw []byte) []byte {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return raw
	}
	return buf.Bytes()
}

var scriptBreakRE = regexp.MustCompile(`<(/?[sS][cC][rR][iI][pP][tT]|!--)`)

// escapeJSONForScript keeps JSON valid inside <script>: "<" can only occur in
// JSON strings, where \u003c is the same character.
func escapeJSONForScript(b []byte) string {
	return scriptBreakRE.ReplaceAllString(string(b), `\u003c$1`)
}
