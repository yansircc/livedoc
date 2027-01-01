# llm-report-html — contributor guide

This repo produces a skill. `make` generates the deliverable in `dist/skill/` (gitignored); `cmd/`, `internal/`, `template/`, `recipes/`, `examples/` are its sources.

For Agent usage, read `dist/skill/SKILL.md` after `make`. Install instructions live in `README.md` only.

## Single source of truth

| Fact | Canonical home | Generators |
|---|---|---|
| Surface catalog + per-surface schema | `internal/schema/manifest-src/surfaces/*.json` | `manifest.json`, `schema.json`, skill, CLI `schema --catalog`, generated HTML runtime catalog |
| Cell / expression schema | `internal/schema/manifest-src/defs/cell*.json`, `expr.json` | `manifest.json`, `schema.json`, validators, skill |
| Math rendering | `internal/render/html/math.go`, `template/scripts/build-runtime.mjs` | render-time TeX validation, native MathML output |
| Operator module compiler, embed/restore, path rule | `internal/runtimejs/` | render/validate operator gate, `extract --with-runtime` |
| Static vs bound text (trusted HTML or plain text) | `template/src/renderData.js` | every list/table/timeline/definition/faq encoder |
| Mistake catalog | `internal/schema/manifest-src/base.json` `presentationNotes` | `manifest.json`, `schema.json`, skill `mistakes.md` |
| Recipes | `recipes/*.json` (Go embed) + `recipes/runtime/*.mjs` | skill `assets/recipes/` (mirrored on `make skill`) |
| Sample reports | `examples/*.json` | skill `assets/examples/`, `make examples` |
| Skill framing / workflow | `internal/skill/templates/*.tmpl.md` | skill files |

Touch the canonical home, run `make`, all derived artifacts update.

## Build

```bash
make             # generate schema, build binary, populate skill folder
make schema      # regenerate internal/schema/schema.json from manifest
make skill       # regenerate dist/skill
make test        # Go tests, recipe validation, real-browser checks (needs Chrome, Node 22)
make examples    # render examples/ to dist/examples
make blind-review A=<dir> B=<dir>   # shuffle two sets of renders for readers
make clean       # remove build output
```

## When modifying the schema

1. Edit `internal/schema/manifest-src/`
2. Run `make` to regenerate schema, rebuild binary, and regenerate skill
3. Run `make test`; semantic validation failures must block render

## When modifying the renderer

- HTML: `template/src/packs/core.js`, `template/src/encodings/`, `template/src/layouts.js`, and `template/src/styles/`. Run `make` to regenerate the schema-derived runtime catalog, build Vite, and re-embed.
- Bound data must only reach the DOM through `setRich({ text })`. Never read `render.*` from a cell value.
- Dark styles go under `@media screen and (prefers-color-scheme: dark)`; print is always light.
- Interaction, layout, and print behaviour are covered by `template/scripts/check-interactions.mjs`.

## When adding a recipe

1. Drop `recipes/<name>.json`
2. If it uses computation, add pure operator modules under `recipes/runtime/` and list them in `runtime.operators`
3. Add description in `recipes/recipes.go` `descriptions` map
4. `make skill` mirrors it into the skill assets

## When adding runtime computation

Do not add a JSON DSL operator. Put report-specific logic in a JS module next to the report:

```js
export default defineOperator({
  name: "tax2025",
  args: ["number"],
  returns: "number",
  pure: true,
  tests: [{ args: [1000], returns: 30 }],
  run(income) { return income * 0.03 }
})
```

The renderer validates contract, tests, type usage, and forbidden runtime APIs before inlining the module into the self-contained HTML.

## When adding a surface type

A bigger change. Touch:
- `internal/schema/manifest-src/surfaces/<type>.json`: add one strict surface entry with metadata
- `template/src/encodings/` or `template/src/layouts.js`: add encoding or layout dispatch
- `template/src/styles/encodings/_<type>.scss` (or `layouts/`): visual treatment
- `make` to rebuild and regenerate skill

Schema validation catches shape errors. Semantic validation catches broken references and blocks render.

## Math formulas

Use `math` sections for display TeX and `\(...\)` for inline formulas in markdown-capable text fields. Do not support `$...$`; it collides with currency prose. KaTeX is render-time only: Go uses it to validate TeX and emit native MathML. The browser does not receive KaTeX CSS, fonts, or formula JS. Chemical notation is available through mhchem `\ce{...}` and physical units through `\pu{...}`.
