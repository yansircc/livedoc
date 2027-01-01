// Command livedoc turns one Markdown file into one self-contained HTML file.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yansircc/livedoc/internal/livedoc"
)

const version = "1.0.0"

const helpText = `livedoc ` + version + ` — one Markdown file in, one self-contained HTML file out.

USAGE
  livedoc validate [doc.md]
  livedoc render   [doc.md] [-o page.html] [--stdout] [--no-open]
  livedoc extract  [page.html] [-o doc.md]
  livedoc version | help

  validate  compile without writing anything; runs the document's tests
  render    write the page and open it; without -o, to a new temporary file
  extract   get back the exact Markdown a page was made from

  Without a file name (or with -), input comes from stdin.
  Problems are reported as file:line: message.

EXIT STATUS
  0  success (warnings may be printed)
  1  the document has errors, or a file could not be read or written
  2  the command line is wrong
`

// usageError is a mistake in the command line, not in a document.
type usageError struct{ error }

func usagef(format string, args ...any) error { return usageError{fmt.Errorf(format, args...)} }

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		var problems livedoc.Problems
		if !errors.As(err, &problems) { // already printed with their lines
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		if errors.As(err, &usageError{}) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, helpText)
		return usagef("no command given")
	}
	command, rest := args[0], args[1:]
	switch command {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, helpText)
		return nil
	case "version", "-v", "--version":
		fmt.Fprintln(stdout, "livedoc "+version)
		return nil
	case "validate", "render", "extract":
	default:
		return usagef("unknown command %q; see livedoc help", command)
	}
	opts, err := parseArgs(command, rest)
	if err != nil {
		return err
	}
	input, err := readInput(opts.input, stdin)
	if err != nil {
		return err
	}
	if command == "extract" {
		return extract(opts, input, stdout, stderr)
	}

	result, err := compile(opts, input, stderr)
	if err != nil {
		return err
	}
	if command == "validate" {
		fmt.Fprintln(stderr, "ok")
		return nil
	}
	return render(opts, result.HTML, stdout, stderr)
}

type options struct {
	input, output  string // "" means stdin or "not given"
	stdout, noOpen bool
}

func parseArgs(command string, args []string) (options, error) {
	var opts options
	named := false
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case (arg == "-o" || arg == "--output") && command != "validate":
			if i++; i >= len(args) || args[i] == "" {
				return opts, usagef("%s needs a file name", arg)
			}
			opts.output = args[i]
		case arg == "--stdout" && command == "render":
			opts.stdout = true
		case arg == "--no-open" && command == "render":
			opts.noOpen = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return opts, usagef("%s has no option %s", command, arg)
		case named:
			return opts, usagef("%s takes one file", command)
		default:
			named = true
			if arg != "-" {
				opts.input = arg
			}
		}
	}

	source, page := opts.input, opts.output
	if command == "extract" {
		source, page = opts.output, opts.input
	}
	if source != "" && !hasExtension(source, ".md", ".markdown") {
		return opts, usagef("%s is not a Markdown file (.md)", source)
	}
	if page != "" && !hasExtension(page, ".html", ".htm") {
		return opts, usagef("%s is not an HTML file (.html)", page)
	}
	if opts.stdout && opts.output != "" {
		return opts, usagef("use either -o or --stdout")
	}
	return opts, nil
}

func hasExtension(path string, extensions ...string) bool {
	for _, extension := range extensions {
		if strings.EqualFold(filepath.Ext(path), extension) {
			return true
		}
	}
	return false
}

func readInput(path string, stdin io.Reader) ([]byte, error) {
	if path == "" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

func compile(opts options, source []byte, stderr io.Writer) (livedoc.Result, error) {
	name, label := "", "stdin"
	if opts.input != "" {
		name, label = filepath.Base(opts.input), opts.input
	}
	result, err := livedoc.Compile(source, livedoc.Options{Dir: filepath.Dir(opts.input), Name: name})
	var problems livedoc.Problems
	errors.As(err, &problems)
	for _, p := range problems {
		fmt.Fprintf(stderr, "%s:%d: %s\n", label, p.Line, p.Message)
	}
	for _, w := range result.Warnings {
		fmt.Fprintf(stderr, "%s:%d: warning: %s\n", label, w.Line, w.Message)
	}
	return result, err
}

func render(opts options, html string, stdout, stderr io.Writer) error {
	if opts.stdout {
		_, err := io.WriteString(stdout, html)
		return err
	}
	path := opts.output
	if path == "" {
		file, err := os.CreateTemp("", "livedoc-*.html")
		if err != nil {
			return err
		}
		path = file.Name()
		if err := file.Close(); err != nil {
			return err
		}
	}
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stderr, "wrote", path)
	if !opts.noOpen {
		if err := openInBrowser(path); err != nil {
			fmt.Fprintln(stderr, "warning: could not open a browser:", err)
		}
	}
	return nil
}

func extract(opts options, page []byte, stdout, stderr io.Writer) error {
	source, err := livedoc.Extract(page)
	if err != nil {
		return err
	}
	if opts.output == "" {
		_, err = stdout.Write(source)
		return err
	}
	if err := os.WriteFile(opts.output, source, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stderr, "wrote", opts.output)
	return nil
}

func openInBrowser(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}
