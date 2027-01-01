# LiveDoc — contributor guide

One Markdown file in, one self-contained HTML file out. `make` builds the deliverable in `dist/skill/` (gitignored).

## One home per fact

| Fact | Home |
| --- | --- |
| What authors may write | `skill/SKILL.md`; its examples are compiled by the Go tests |
| Live language: grammar | `web/src/live/parse.js` |
| Live language: names, types, cost, tests | `web/src/live/compile.js` |
| Live language: meaning of every operation, number format, input domain | `web/src/live/evaluate.js`, run both at render time and in the browser |
| Mermaid subset | `web/src/diagram/mermaid.js`; layout in its sibling files |
| Markdown extensions (`{{ }}`, `$`, CJK emphasis) | `internal/livedoc/syntax.go` |
| Allowed HTML, tabs | `internal/livedoc/rawhtml.go` |
| Page shell and source slot | `internal/livedoc/page.html`, `page.go` |
| Browser behaviour | `web/src/reader.js` |

## Invariants

- The Markdown file is the only source. No configuration, side files, or structure in another format. JSON appears only as internal serialization and tool manifests.
- The HTML body is complete without scripts. `reader.js` only adds what a reader's action needs.
- There is one evaluator. Never compute or format a live value in Go or in `reader.js`.
- A result is current or shown as “—”. An invalid input has no value, and neither has anything that depends on it.
- Every problem has a source line, and a document with problems writes nothing. Content is never dropped silently.
- Source text reaches the page only escaped. The page makes no network request.

## Build

```bash
make             # web assets, binary, dist/skill
make test        # Go tests and the real-browser check (Chrome, Node 22)
make examples    # render examples/ to dist/examples
make blind-review A=<dir> B=<dir>   # shuffle two sets of pages for readers
make clean
```

`web/scripts/build.mjs` writes `internal/livedoc/assets/`, which Go embeds; run `make` after changing anything in `web/`.

The render-time engine is goja, not V8. It accepts `\p{…}` in regular expressions but never matches it, so character classes are spelled out in `web/src/names.js`.

Dark styles go under `@media screen and (prefers-color-scheme: dark)`; print is always light.

## Changing the live language

Add the operation to `evaluate.js`, its type rule to `compile.js`, a case to `TestValues` and `TestProblems`, and a line to `SKILL.md`. Keep programs total: no recursion, no loops, no access to the page.
