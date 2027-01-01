# Surfaces

This document is generated from the report manifest via `schema.json`'s `x-surface-catalog` and per-section `$defs`. {{ .SurfaceCount }} surface types total.

Choose by the shape of the content; `composition.md` has the decision table.

## Content surfaces (leaf)
{{ range .Encodings }}
### `{{ .Name }}`

{{ .Usage }}

Fields: {{ range $i, $f := .Fields }}{{ if $i }}, {{ end }}`{{ $f }}`{{ end }}

```json
{{ .Example }}
```
{{ end }}

## Container surfaces (recursive)
{{ range .Layouts }}
### `{{ .Name }}`

{{ .Usage }}

Fields: {{ range $i, $f := .Fields }}{{ if $i }}, {{ end }}`{{ $f }}`{{ end }}

```json
{{ .Example }}
```
{{ end }}

## Discovering more

- `llm-report-html schema --catalog` — terse table form
- `llm-report-html schema --example <name>` — single working snippet
- `llm-report-html schema --examples` — every surface's snippet
- `llm-report-html schema --json` — full machine-readable schema
