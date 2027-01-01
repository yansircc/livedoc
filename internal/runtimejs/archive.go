package runtimejs

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// The browser script is the only copy of each module inside a rendered report.
// Embedding rewrites a few byte ranges (the export header, sequences that would
// terminate a <script> element); every rewrite is recorded as a Patch, so the
// original file is a pure function of (script, ModuleRecord).

// Patch replaces Len bytes at offset At of the embedded module with Text.
type Patch struct {
	At   int    `json:"at"`
	Len  int    `json:"len"`
	Text string `json:"text"`
}

// ModuleRecord locates one module inside the browser script and undoes its
// rewrites. At/Len are byte offsets into the browser script.
type ModuleRecord struct {
	Path    string  `json:"path"`
	At      int     `json:"at"`
	Len     int     `json:"len"`
	SHA256  string  `json:"sha256"`
	Patches []Patch `json:"patches"`
}

// ModuleFile is a module restored to its original bytes.
type ModuleFile struct {
	Path   string // cleaned, relative to the report JSON
	Source string
}

var (
	embedRewriteRE = regexp.MustCompile(defaultExportRE.String() + `|(?i:</script)|<!--`)
)

// embedModule turns module source into a function body that is safe inside an
// inline <script>, plus the patches that turn it back.
func embedModule(source string) (string, []Patch) {
	var out strings.Builder
	var patches []Patch
	last := 0
	for _, m := range embedRewriteRE.FindAllStringIndex(source, -1) {
		original := source[m[0]:m[1]]
		out.WriteString(source[last:m[0]])
		replacement := "return defineOperator("
		switch {
		case original == "<!--":
			replacement = `<\x21--`
		case original[0] == '<':
			replacement = `<\/` + original[2:]
		}
		patches = append(patches, Patch{At: out.Len(), Len: len(replacement), Text: original})
		out.WriteString(replacement)
		last = m[1]
	}
	out.WriteString(source[last:])
	return out.String(), patches
}

func (r ModuleRecord) restore(script string) (string, error) {
	if r.At < 0 || r.Len < 0 || r.At > len(script) || r.Len > len(script)-r.At {
		return "", fmt.Errorf("module %q: recorded range is outside the embedded script", r.Path)
	}
	embedded := script[r.At : r.At+r.Len]
	var out strings.Builder
	last := 0
	for _, p := range r.Patches {
		if p.At < last || p.Len < 0 || p.At > len(embedded) || p.Len > len(embedded)-p.At {
			return "", fmt.Errorf("module %q: recorded patch is out of range", r.Path)
		}
		out.WriteString(embedded[last:p.At])
		out.WriteString(p.Text)
		last = p.At + p.Len
	}
	out.WriteString(embedded[last:])
	source := out.String()
	if sourceDigest(source) != r.SHA256 {
		return "", fmt.Errorf("module %q: checksum mismatch, the embedded code was modified or truncated", r.Path)
	}
	return source, nil
}

// RestoreModules returns the original files for every declared operator path.
// Records must match the declaration exactly: a partial project is an error.
func RestoreModules(script string, records []ModuleRecord, declared []string) ([]ModuleFile, error) {
	if len(records) != len(declared) {
		return nil, fmt.Errorf("report declares %d runtime module(s) but embeds %d", len(declared), len(records))
	}
	seen := make(map[string]bool, len(records))
	files := make([]ModuleFile, 0, len(records))
	for i, record := range records {
		if record.Path != declared[i] {
			return nil, fmt.Errorf("embedded module %q does not match declared runtime.operators %q", record.Path, declared[i])
		}
		path, err := cleanOperatorPath(record.Path)
		if err != nil {
			return nil, err
		}
		if seen[path] {
			return nil, fmt.Errorf("runtime.operators %q: duplicate module path", record.Path)
		}
		seen[path] = true
		source, err := record.restore(script)
		if err != nil {
			return nil, err
		}
		files = append(files, ModuleFile{Path: path, Source: source})
	}
	return files, nil
}

// cleanOperatorPath is the single path rule for reading modules at render time
// and writing them at extract time.
func cleanOperatorPath(specPath string) (string, error) {
	if filepath.IsAbs(specPath) {
		return "", fmt.Errorf("runtime.operators %q: absolute paths are not allowed", specPath)
	}
	clean := filepath.Clean(filepath.FromSlash(specPath))
	if clean == "." || !filepath.IsLocal(clean) {
		return "", fmt.Errorf("runtime.operators %q: path must stay under the report directory", specPath)
	}
	if ext := filepath.Ext(clean); ext != ".js" && ext != ".mjs" {
		return "", fmt.Errorf("runtime.operators %q: module must end in .js or .mjs", specPath)
	}
	return clean, nil
}

func sourceDigest(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}
