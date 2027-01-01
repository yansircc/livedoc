package main

import (
	"fmt"
	"os"
)

const version = "v0.13.0"

type exitCodeError struct {
	code int
}

func (e exitCodeError) Error() string { return "" }

func main() {
	if err := run(os.Args[1:]); err != nil {
		code := 1
		if e, ok := err.(exitCodeError); ok {
			code = e.code
		} else {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		os.Exit(code)
	}
}

func run(args []string) error {
	if len(args) < 1 {
		fmt.Fprint(os.Stderr, helpText)
		return exitCodeError{code: 2}
	}

	switch args[0] {
	case "render":
		return cmdRender(args[1:])
	case "validate":
		return cmdValidate(args[1:])
	case "extract":
		return cmdExtract(args[1:])
	case "schema":
		return cmdSchema(args[1:])
	case "recipe":
		return cmdRecipe(args[1:])
	case "skill":
		return cmdSkill(args[1:])
	case "version", "--version", "-v":
		fmt.Println("llm-report-html " + version)
		return nil
	case "-h", "--help", "help":
		fmt.Print(helpText)
		return nil
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", args[0])
		fmt.Fprint(os.Stderr, helpText)
		return exitCodeError{code: 2}
	}
}

const helpText = `llm-report-html ` + version + ` — render typed JSON to a self-contained HTML report.

USAGE
  llm-report-html <command> [args]

COMMANDS
  render   <doc.json> [--target html|json] [-o out] [--source-json path]
           [--stdout] [--no-open]
                                       html (default): writes one HTML file and
                                       opens it. Without -o it goes to a new,
                                       uniquely named temp file.
                                       The report carries its own source, so a
                                       file input writes no JSON. Piped input
                                       also saves <out>.json, as a new file only:
                                       if it exists, render fails and writes
                                       nothing. --source-json names the source
                                       file yourself (replaces it if present).
                                       json: prints to stdout (use -o for file).
                                       --stdout: pipe any target to stdout;
                                       writes no files unless --source-json.
  validate <doc.json>                 schema + semantic validation + warnings
  extract  <report.html> [-o doc.json]
                                       pull the JSON source out of a report; a
                                       note on stderr says if modules are missing
  extract  <report.html> --with-runtime -o <project-dir>
                                       restore report.json plus every operator
                                       module at its relative path; the directory
                                       must be new or empty
  schema   [--catalog | --example <s> | --examples | --operators | --json]
                                       inspect the schema
  recipe   list | recipe show <name>   vetted case studies
  skill    [--output-dir <path>] [--stdout]
                                       regenerate Agent skill files
  version  | -v | --version
  help     | -h | --help               this message

  Stdin works on render/validate/extract when path is omitted.
  To change a report: extract, edit the JSON, render. Never edit the HTML.

AGENT GUIDE
  ` + "`make`" + ` builds a self-contained skill in dist/skill (SKILL.md, references,
  examples, and this binary). Install it with:
    ln -s "$PWD/dist/skill" ~/.claude/skills/llm-report-html

  Or browse the schema directly: ` + "`llm-report-html schema --catalog`" + `
`
