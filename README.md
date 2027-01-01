# llm-report-html

An Agent skill that turns typed JSON into one self-contained HTML report: optionally interactive, readable on a phone, printable, and never dependent on a network or a neighbouring file.

```
report.json (Agent writes)  →  llm-report-html render  →  report.html
```

`make` builds the deliverable, `dist/skill/`. Everything else in this repository exists to produce it.

---

## Install

**To build** you need:

| Tool | Version |
|---|---|
| Go | ≥ 1.22 |
| Node.js with npm | ≥ 22.12 (20.19+ builds, but the browser tests need 22) |
| make, a POSIX shell | on Windows use WSL or Git Bash |
| Chrome, Chromium, or Edge | only for `make test`; set `CHROME_BIN` if it is not in a standard location |

`npm` downloads the renderer's build dependencies on first run.

```bash
git clone https://github.com/yansir/llm-report-html.git && cd llm-report-html
make                                                        # builds dist/skill
mkdir -p ~/.claude/skills
ln -s "$PWD/dist/skill" ~/.claude/skills/llm-report-html    # Claude Code
```

For other agents, link or copy `dist/skill` into their skill directory. Moving from an earlier checkout? Replace links that point at `.claude/skills/llm-report-html`; that folder no longer exists.

**To use** the built skill you need nothing else: `dist/skill/bin/llm-report-html` is a self-contained binary for the OS and architecture it was built on. Build again for a different platform. Readers only need a current browser.

```
dist/skill/
├── SKILL.md              entry point for the agent
├── references/           loaded on demand
├── assets/examples/      complete Chinese sample reports
├── assets/recipes/       technique samples for computed reports
└── bin/llm-report-html   the CLI
```

`make install` additionally copies the CLI to `~/.local/bin/` for use in a shell.

---

## Use

```bash
llm-report-html validate recipes/calculator.json
llm-report-html render   recipes/calculator.json -o calc.html
```

With a file as input, `render` writes only the HTML you name; without `-o` it creates a new temp file. Add `--source-json calc.json` if you also want the JSON, `--no-open` for headless runs.

Piped input has no file of its own, so `render -o calc.html < doc.json` also saves `calc.json`. It only ever creates that file: if it already exists, `render` fails and leaves both files untouched. `--source-json` picks a different path, and `--stdout` writes no file.

The report carries its own source, so nothing else has to be kept:

```bash
llm-report-html extract calc.html -o doc.json                  # JSON only
llm-report-html extract calc.html --with-runtime -o project/   # report.json + operator modules
```

`--with-runtime` restores every module byte for byte at its relative path, after checking checksums. It requires a new or empty directory and refuses damaged reports and paths that leave the directory. `report.json` keeps every token of the original, re-indented. Reports rendered before v0.13 that use modules did not record them, so only their JSON can be extracted.

Plain `extract` prints a note on stderr when the report needs modules the JSON does not include; stdout is always pure JSON.

The `JSON` button at the top right of a report previews the source in place and offers a download of the same JSON, and says so when calculation modules are not included.

Full CLI: `llm-report-html -h`.

---

## Samples and reader review

`examples/` holds a status report, an option comparison, and a tutorial in Chinese. Business data in them is synthetic and labelled as such; the tutorial's command output is real.

```bash
make examples       # render them to dist/examples/
```

To find out whether a change really reads better, run a blind review with real readers: `examples/blind-review.md`.

---

## Single source of truth

The manifest modules (`internal/schema/manifest-src/`) are the canonical contract source. They generate `internal/schema/manifest.json` and `internal/schema/schema.json`; validators, renderer dispatch metadata, type bindings, and the entire skill folder derive from the generated schema.

```bash
llm-report-html schema --json | npx -y json-schema-to-typescript > types.d.ts
```

Strict validation rejects unknown fields, wrong types, and bad enum values with single-line errors:
```
schema validation failed:
  /sections/0/kind: value must be one of "info","warn","danger","success"
  /sections/3/level: must be <= 4 but found 7
```

`make` regenerates schema, renderer catalog, SKILL.md, and `references/*.md`. Generated skill files are gitignored — every clone reproduces them deterministically.

---

## Architecture in one paragraph

The Go renderer validates source JSON, validates and tests any declared JS operator modules, derives report features, precompiles Markdown, code highlighting, and TeX formulas into render-only HTML/MathML, and then inlines only the runtime packs/CSS required by that feature set. The browser dispatcher renders each section by `type` to either a content surface (leaf, e.g., `paragraph`, `table`, `diagram`, `math`) or a layout container (e.g., `tabs`, `details`). Reactivity is present only when bindings or inputs require it; typed cell expressions can read cells, literals, or call validated operators. `diagram` is structured JSON rendered by first-class SVG backends; diagram runtime is selected by backend family so dagre-backed kinds share one pack instead of duplicating layout code. The original JSON stays in the `report-data` slot for `extract` and the `JSON` download. Operator modules are embedded once, as the script that runs; `report-modules` records the few rewritten bytes and a checksum, which is enough to restore the original files. Arrays bound to cells use the same encoders as static ones but are always inserted as plain text. Derived render data lives separately in `report-render-data`. The TOC is generated from rendered `h2`-`h4` headings and starts folded.

---

## Project layout

```
dist/skill/                            the deliverable (generated, gitignored)

cmd/llm-report-html/                  CLI entry (Go)
internal/
├── runtimejs/                         operator module compiler, embed/restore
├── schema/manifest-src/               canonical report contract source modules
├── schema/manifest.json               generated manifest artifact
├── schema/schema.json                 generated JSON Schema
├── schema/                            Go validator + helpers
├── skill/                             skill-gen package + templates
├── render/html/                       Vite-built runtime packs + HTML shell, embedded by Go
└── lint/                              Semantic validation + presentation warnings
recipes/*.json                         vetted technique case studies (Go-embedded)
recipes/runtime/*.mjs                  recipe operator modules
template/                              Vite source for the HTML renderer
examples/                              Chinese sample reports, blind-review guide
template/fixtures/                     test documents
```

Contributor guide: `CLAUDE.md`.

---

## Design principles

- **JSON owns report structure.** Agents and humans never write HTML or CSS. Computation beyond literal/cell wiring belongs in pure JS operator modules, not ad hoc JSON logic.
- **HTML is the only deliverable.** Single-file, no network, no toolchain at consumption time.
- **Manifest modules are the contract source.** All derived artifacts (manifest, schema, validators, dispatch metadata, types, skill, docs) generate from `manifest-src/`.
- **Bounded expressiveness.** 20 surfaces, typed cells, pure operator modules with contract tests, no raw HTML/JS escape hatch inside JSON.
- **Single renderer.** HTML is the only deliverable. Unsupported targets fail.

---

## License

MIT.
