package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	htmlrender "github.com/yansir/llm-report-html/internal/render/html"
)

type renderOptions struct {
	target     string
	inPath     string
	outPath    string
	sourcePath string // explicit --source-json target; "" means do not write one
	stdout     bool
	noOpen     bool
}

func cmdRender(args []string) error {
	opts, err := parseRenderArgs(args)
	if err != nil {
		return err
	}

	if err := checkRenderPaths(opts); err != nil {
		return err
	}

	raw, err := readInput(opts.inPath)
	if err != nil {
		return err
	}
	_, operators, err := validateAndCompile(raw, opts.inPath)
	if err != nil {
		return err
	}

	var out string
	switch opts.target {
	case "html":
		out, err = htmlrender.RenderWithOptions(raw, htmlrender.Options{
			SourceName: sourceName(opts),
			Operators:  operators,
		})
		if err != nil {
			return err
		}
	case "json":
		out = string(raw)
	}

	if opts.sourcePath != "" {
		if err := writeSourceJSON(opts.sourcePath, raw, os.O_TRUNC); err != nil {
			return err
		}
	}

	if opts.stdout || (opts.target == "json" && opts.outPath == "") {
		_, err := os.Stdout.WriteString(out)
		return err
	}

	htmlPath, err := writeReport(opts, raw, out)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", htmlPath)

	if opts.target == "html" && !opts.noOpen {
		if err := openInBrowser(htmlPath); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not open in browser: %v\n", err)
		}
	}
	return nil
}

// checkRenderPaths rejects path combinations where one file would silently
// replace another. Every file render writes is named by the user or new.
func checkRenderPaths(opts renderOptions) error {
	if opts.sourcePath != "" && opts.target != "html" {
		return errors.New("--source-json only applies to --target html")
	}
	if sameFile(opts.outPath, opts.inPath) {
		return fmt.Errorf("output %s is the input file; choose another -o path", opts.outPath)
	}
	if !opts.stdout && sameFile(opts.sourcePath, opts.outPath) {
		return fmt.Errorf("--source-json and -o both point to %s", opts.outPath)
	}
	if sameFile(opts.sourcePath, opts.inPath) {
		return fmt.Errorf("--source-json %s is the input file; it is already the source", opts.sourcePath)
	}
	return nil
}

// sourceName is the file name offered by the report's JSON download.
func sourceName(opts renderOptions) string {
	path := opts.inPath
	if opts.outPath != "" {
		path = opts.outPath
	}
	if path == "" {
		return "report.json"
	}
	return stem(path) + ".json"
}

func stem(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func parseRenderArgs(args []string) (renderOptions, error) {
	opts := renderOptions{target: "html"}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--target" || a == "-t":
			if i+1 >= len(args) {
				return opts, errors.New("--target requires a value")
			}
			opts.target = args[i+1]
			i++
		case a == "-o" || a == "--output":
			if i+1 >= len(args) {
				return opts, errors.New("-o requires a path")
			}
			opts.outPath = args[i+1]
			i++
		case a == "--source-json":
			if i+1 >= len(args) {
				return opts, errors.New("--source-json requires a path")
			}
			opts.sourcePath = args[i+1]
			i++
		case a == "--stdout":
			opts.stdout = true
		case a == "--no-open":
			opts.noOpen = true
		case strings.HasPrefix(a, "-"):
			return opts, fmt.Errorf("unknown flag: %s", a)
		default:
			if opts.inPath != "" {
				return opts, errors.New("multiple input files not supported")
			}
			opts.inPath = a
		}
	}
	if opts.target != "html" && opts.target != "json" {
		return opts, fmt.Errorf("unknown target %q (try: html, json)", opts.target)
	}
	return opts, nil
}

// writeReport writes the rendered output and returns its path. Piped input has
// no file of its own, so its source is saved beside the HTML, but only as a new
// file: if that name is taken, neither file is touched.
func writeReport(opts renderOptions, raw []byte, body string) (path string, err error) {
	path = opts.outPath
	if path == "" {
		if path, err = reserveTempHTML(opts.inPath); err != nil {
			return "", err
		}
		defer func() {
			if err != nil {
				os.Remove(path)
			}
		}()
	}
	if opts.target == "html" && opts.inPath == "" && opts.sourcePath == "" {
		sibling := filepath.Join(filepath.Dir(path), stem(path)+".json")
		if sameFile(sibling, path) {
			return "", fmt.Errorf("source JSON for piped input would replace %s; use a .html output or --source-json <path>", path)
		}
		err = writeSourceJSON(sibling, raw, os.O_EXCL)
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%s already exists; nothing was written. Choose another -o, or name the source file with --source-json <path>", sibling)
		}
		if err != nil {
			return "", err
		}
		defer func() {
			if err != nil {
				os.Remove(sibling)
			}
		}()
	}
	return path, os.WriteFile(path, []byte(body), 0644)
}

// writeSourceJSON saves re-indented source. mode is os.O_TRUNC for a path the
// user named, os.O_EXCL for one we derived.
func writeSourceJSON(path string, raw []byte, mode int) error {
	pretty, err := indentJSON(raw)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|mode, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(pretty)
	if err = errors.Join(err, f.Close()); err != nil {
		if mode == os.O_EXCL {
			os.Remove(path)
		}
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s (source JSON)\n", path)
	return nil
}

// reserveTempHTML creates a new uniquely named file, so concurrent or repeated
// renders never replace each other.
func reserveTempHTML(inPath string) (string, error) {
	base := "llm-report"
	if inPath != "" {
		base = strings.ReplaceAll(stem(inPath), "*", "_")
	}
	f, err := os.CreateTemp("", base+"-*.html")
	if err != nil {
		return "", err
	}
	return f.Name(), f.Close()
}

func openInBrowser(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "linux":
		cmd = exec.Command("xdg-open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default:
		return nil
	}
	return cmd.Start()
}
