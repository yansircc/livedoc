---
name: llm-report-html
description: Render typed JSON to one self-contained HTML report with the bundled `llm-report-html` CLI. Use for status reports, option comparisons, tutorials, briefings, FAQs, glossaries, calculators, and filterable lists that someone will open in a browser, print, or receive as a file. Not for plain Markdown answers, multi-page sites, or apps that need a network.
---

# llm-report-html

You write JSON; the CLI validates it and renders one HTML file that needs no network and no neighbouring files.

Set `LLM_REPORT_SKILL` to the directory containing this `SKILL.md` and prepend `$LLM_REPORT_SKILL/bin` to `PATH`. The binary there is self-contained: no Go, Node, or generator checkout is needed to use the skill. It is built for one OS and architecture; if it does not start on this machine, rebuild the skill from the repository.

## What makes the report good

Settle these before choosing surfaces. They decide the content; nothing below overrides the user's brief.

1. **Conclusion.** What should the reader know or decide? Put it first, in plain words, with the scope it holds for.
2. **Evidence.** Each claim that matters names its source, date, and measure. Separate what was measured, what someone reported, and what you infer. Never invent figures, quotes, or sources; label sample data as sample data.
3. **Uncertainty.** Say what is unknown, which assumption the conclusion leans on, and what would change it. Place it near the claim it limits, not in a closing disclaimer. If nothing material is uncertain, do not manufacture a caveat.

Then cut whatever does not serve the reader's question. If a gap in the brief would change the conclusion, ask; otherwise state your assumption and proceed.

A short report made of a few headings, paragraphs, and one table is a good report. Use another surface when the content has that shape, never for variety. `references/composition.md` covers structure for the common report types, and `assets/examples/` holds complete reports to compare against.

## Workflow

```bash
llm-report-html validate my.json            # schema and semantic errors, warnings
llm-report-html render   my.json -o my.html # add --no-open for headless runs
```

Open the result and read it once as the recipient before delivering.

With a file as input, `render` writes only the HTML. Piped input also saves `<out>.json` and fails without writing anything if that file exists; prefer a file input. The HTML carries its own JSON source, so:

```bash
llm-report-html extract my.html -o my.json                    # JSON only
llm-report-html extract my.html --with-runtime -o project/    # report.json + operator modules
```

`project/` must be new or empty. Use `--with-runtime` whenever the report has `runtime.operators`; the JSON alone cannot be rendered without its modules. To change a report: extract, edit the JSON, render. Do not read or edit the HTML itself; it is mostly runtime code.

## Surface palette ({{ .SurfaceCount }} total)

Each line: name — when to pick → minimal field shape. For full examples, see `references/surfaces.md`.

**Content (leaf):**
{{ range .Encodings -}}
- `{{ .Name }}` — {{ .Usage }} → `{type:"{{ .Name }}"{{ range .Fields }}, {{ . }}{{ end }}}`
{{ end }}
**Container (recursive):**
{{ range .Layouts -}}
- `{{ .Name }}` — {{ .Usage }} → `{type:"{{ .Name }}"{{ range .Fields }}, {{ . }}{{ end }}}`
{{ end }}

Notes:
- Two or more `heading` sections (levels 2–4) produce a table of contents, folded by default; its links open folded targets.
- Printing expands every tab and fold, so they can hold detail without losing it on paper.
- `code.lang` is highlighted at render time when the language is recognized. Unknown languages render as escaped plain code.
- Math uses explicit TeX: block formulas use `{"type":"math","tex":"..."}`; inline formulas use `\(...\)`. Chemical notation supports mhchem `\ce{...}` and `\pu{...}`. Never use `$...$`.

## Reactive cells (optional, for interactivity)

One top-level `cells` map makes a static report interactive. Simple wiring stays in JSON; non-trivial computation goes into JS operator modules listed under `runtime.operators`.

```json
"runtime": { "operators": ["./runtime/tax2025.mjs"] },
"cells": {
  "income": { "kind": "input", "type": "number", "default": 1000 },
  "tax": {
    "kind": "computed",
    "type": "number",
    "expr": { "call": "tax2025", "args": [{ "cell": "income" }] }
  }
}
```

Read a cell with `{"$bind": "name"}` in `stat.value`, `section.if`, or a whole array field (`list.items`, `table.rows`, `timeline.items`, `definition.items`, `faq.items`), and with `{$bind:name}` inside text. Bound arrays show as plain text and get an empty state automatically; Markdown is only for text written in the JSON. Operator modules are validated and tested before render.

Two technique examples:
- `assets/recipes/calculator.json` — cells + JS tax operators
- `assets/recipes/filtered-list.json` — array binding + section.if + JS list operators

## References (load on demand)

- `references/composition.md` — structuring status reports, comparisons, and tutorials; stating evidence and uncertainty
- `references/surfaces.md` — fields and an example for every surface
- `references/reactivity.md` — cells, bindings, conditionals, arrays
- `references/operators.md` — JS operator module contract
- `references/mistakes.md` — validation errors and rendering pitfalls
- `references/type-bindings.md` — TypeScript / Python types from the schema
- `assets/examples/` — complete Chinese reports: status, comparison, tutorial (synthetic data)

`llm-report-html schema --json` is the machine-readable contract; `llm-report-html -h` lists every command.
