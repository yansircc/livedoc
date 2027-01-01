package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	htmlrender "github.com/yansir/llm-report-html/internal/render/html"
	"github.com/yansir/llm-report-html/internal/runtimejs"
)

// projectJSONName is the report file inside an extracted project directory.
// Operator modules must end in .js/.mjs, so it can never collide with one.
const projectJSONName = "report.json"

func cmdExtract(args []string) error {
	var inPath, outPath string
	withRuntime := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "--output":
			if i+1 >= len(args) {
				return errors.New("-o requires a path")
			}
			outPath = args[i+1]
			i++
		case a == "--with-runtime":
			withRuntime = true
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag: %s", a)
		default:
			if inPath != "" {
				return errors.New("extract takes one HTML file")
			}
			inPath = a
		}
	}
	if withRuntime && outPath == "" {
		return errors.New("extract --with-runtime requires -o <project-dir>")
	}
	if sameFile(inPath, outPath) {
		return fmt.Errorf("output %s is the input file; choose another -o path", outPath)
	}
	raw, err := readInput(inPath)
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}
	data, err := extractDataSlot(raw)
	if err != nil {
		return err
	}
	source, err := indentJSON(data)
	if err != nil {
		return fmt.Errorf("extract: %w", err)
	}
	if !withRuntime {
		if err := writeOutput(outPath, string(source)); err != nil {
			return err
		}
		return noteMissingModules(raw, data)
	}

	modules, err := extractModules(raw, data)
	if err != nil {
		return fmt.Errorf("extract --with-runtime: %w", err)
	}
	if err := writeProject(outPath, source, modules); err != nil {
		return fmt.Errorf("extract --with-runtime: %w", err)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d runtime module(s))\n", filepath.Join(outPath, projectJSONName), len(modules))
	return nil
}

func extractDataSlot(html []byte) ([]byte, error) {
	body, ok, err := scriptSlot(html, htmlrender.DataSlotID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New(`not a llm-report-html artifact: missing <script id="report-data">`)
	}
	// Reports before v0.13 escaped comments with `\!`, which is not valid JSON
	// and therefore cannot be author content.
	body = bytes.ReplaceAll(body, []byte(`<\!--`), []byte("<!--"))
	return body, nil
}

// noteMissingModules tells the user, on stderr only, that the JSON of a computed
// report cannot be rendered by itself.
func noteMissingModules(html, data []byte) error {
	operators, err := declaredOperators(data)
	if err != nil || len(operators) == 0 {
		return err
	}
	_, recorded, err := scriptSlot(html, htmlrender.ModulesSlotID)
	if err != nil {
		return err
	}
	if recorded {
		fmt.Fprintf(os.Stderr, "note: JSON only; the %d runtime module(s) it needs are not included. "+
			"To restore them: extract <report.html> --with-runtime -o <project-dir>\n", len(operators))
	} else {
		fmt.Fprintf(os.Stderr, "note: JSON only; the %d runtime module(s) it needs are not included. "+
			"This report was rendered before v0.13 and did not record them, so --with-runtime cannot restore them; "+
			"keep the original module files\n", len(operators))
	}
	return nil
}

func declaredOperators(data []byte) ([]string, error) {
	var doc struct {
		Runtime struct {
			Operators []string `json:"operators"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse embedded report: %w", err)
	}
	return doc.Runtime.Operators, nil
}

func extractModules(html, data []byte) ([]runtimejs.ModuleFile, error) {
	operators, err := declaredOperators(data)
	if err != nil || len(operators) == 0 {
		return nil, err
	}
	manifest, ok, err := scriptSlot(html, htmlrender.ModulesSlotID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("report uses %d runtime module(s) but carries no module record (rendered before v0.13); "+
			"re-render it from the original project, or extract the JSON alone without --with-runtime", len(operators))
	}
	var records []runtimejs.ModuleRecord
	if err := json.Unmarshal(manifest, &records); err != nil {
		return nil, fmt.Errorf("module record is damaged: %w", err)
	}
	script, ok, err := scriptSlot(html, htmlrender.OperatorsSlotID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("embedded module code is missing")
	}
	return runtimejs.RestoreModules(string(script), records, operators)
}

// scriptSlot returns the raw body of <script ... id="ID" ...>. It tolerates any
// attribute order; quotes inside JSON slots are escaped, so the first id match
// is the element itself.
func scriptSlot(html []byte, id string) ([]byte, bool, error) {
	idx := bytes.Index(html, []byte(`id="`+id+`"`))
	if idx < 0 {
		return nil, false, nil
	}
	gt := bytes.IndexByte(html[idx:], '>')
	if gt < 0 {
		return nil, false, errors.New("malformed HTML: unterminated <script> tag")
	}
	start := idx + gt + 1
	end := bytes.Index(html[start:], []byte("</script>"))
	if end < 0 {
		return nil, false, fmt.Errorf(`malformed HTML: unterminated <script id="%s">`, id)
	}
	return html[start : start+end], true, nil
}

// writeProject creates a complete project in a new or empty directory. Files
// are staged inside the directory first, so a failure leaves no partial project.
func writeProject(dir string, source []byte, modules []runtimejs.ModuleFile) (err error) {
	created := false
	if entries, readErr := os.ReadDir(dir); readErr == nil {
		if len(entries) > 0 {
			return fmt.Errorf("%s is not empty; refusing to overwrite", dir)
		}
	} else if errors.Is(readErr, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		created = true
	} else {
		return readErr
	}

	stage, err := os.MkdirTemp(dir, ".llm-report-extract-")
	if err != nil {
		return err
	}
	defer func() {
		os.RemoveAll(stage)
		if err != nil && created {
			os.Remove(dir)
		}
	}()

	files := append([]runtimejs.ModuleFile{{Path: projectJSONName, Source: string(source)}}, modules...)
	for _, file := range files {
		if err := writeNewFile(filepath.Join(stage, file.Path), file.Source); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.Rename(filepath.Join(stage, entry.Name()), filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func writeNewFile(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
