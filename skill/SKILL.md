---
name: livedoc
description: Write one Markdown file and turn it into one self-contained HTML page that reads well on phones, prints, works offline, and can recalculate its own text when a reader changes an input. Use when the user wants a document, report, guide, comparison, estimate, or calculator delivered as an HTML file, or wants to edit a page LiveDoc made.
---

# LiveDoc

You write Markdown. `livedoc` turns it into a single HTML file. There is nothing else to configure and no second file to keep: the page carries its own source.

```bash
bin/livedoc validate doc.md                       # check, and run the document's tests
bin/livedoc render doc.md -o doc.html --no-open   # write the page
bin/livedoc extract doc.html -o doc.md            # get the exact source back
```

Run the binary from this skill's directory. Fix every `file:line: message` and render again. To change an existing page, extract, edit the Markdown, and render; never edit the HTML.

## Write for the reader

- Open with the answer, then the reasons, then detail. Use the structure the content needs, not a template.
- Write in the reader's language. Say where facts come from, and what is assumed or unknown.
- Most documents need no live block. Add one only when readers would want to try their own numbers.

## Markdown

Ordinary Markdown with GitHub tables, task lists, footnotes, and definition lists. The first `#` heading is the title; a folded table of contents appears by itself.

| For | Write |
| --- | --- |
| Fold | `<details>`, `<summary>title</summary>`, blank line, Markdown, blank line, `</details>` |
| Tabs | neighbouring folds with the same name: `<details name="os">` |
| Callout | `> [!NOTE]`, also `TIP`, `IMPORTANT`, `WARNING`, `CAUTION`; text after the marker is the title |
| Formula | `$E=mc^2$`, or `$$` on lines of its own; chemistry with `\ce{}` |
| Image | `![description](local.png "caption")`; the file is embedded, remote images are rejected |
| Diagram | a `mermaid` fence: `flowchart`, `sequenceDiagram`, `stateDiagram-v2`, `erDiagram`, `mindmap`, or `quadrantChart` |

Diagrams accept a subset of Mermaid: no subgraphs, styling, notes, or loops. HTML is limited to small inline tags such as `<sub>`, `<kbd>`, `<mark>`, and `<br>`. Both report what they do not accept.

## Live text

A `live` fence declares inputs, values, and tests. Its inputs appear as controls where the fence stands. Anywhere in the text, `{{expression}}` shows a result and follows the inputs.

````markdown
# 每月还 {{月供 : ,0}} 元

```live
input 本金 "贷款本金（元）" = 1000000 in 10000..10000000 step 10000
input 年利率 = 3.5% in 0%..10% step 0.05%
input 年数 = 30 in 10 | 20 | 30

# 缩进的行接着上一句
月利率 = 年利率 / 12
期数 = 年数 * 12
月供 =
  if 月利率 == 0 then 本金 / 期数
  else 本金 * 月利率 / (1 - (1 + 月利率) ^ -期数)
总利息 = 月供 * 期数 - 本金
占比(部分, 全部) = 部分 / 全部

提示 =
  if 总利息 > 本金 then "利息超过了本金。"
  else "利息是本金的 {{占比(总利息, 本金) : 0%}}。"

test round(月供, 2) == 4490.45
test 月供 == 本金 / 360 with 年利率 = 0%
```

{{年数}} 年共付利息 **{{总利息 : ,0}}** 元。{{提示}}
````

- `input name "label" = default in domain step n`. The label, `in`, and `step` are optional. A domain is a range (`0..100`, `0..`) or choices (`"a" | "b"`). The default's type decides the control: number, text, or `true`/`false`. A range with a step also gets a slider.
- `name = expression` and `name(x, y) = expression`. Order does not matter; recursion is an error. Names may be Chinese. Indented lines continue a statement; `#` starts a comment.
- Operators: `+ - * / ^`, `== != < <= > >=`, `and or not`, `if … then … else …`. `3.5%` is 0.035. Functions: `min max abs round(x, digits) floor ceil sqrt mod exp ln`.
- Text goes in double quotes and may contain `{{ }}`; that is also how text is joined.
- Formats follow a colon: `0`, `0.00`, `,0`, `,0.00`, `0%`, `0.0%`. Without one, a number shows as it is.
- `test condition with input = value, …` runs on every validate and render. Write one for the default case and for each branch or boundary, using results obtained independently.

`{{ }}` is ordinary text in a document without a live fence, and always in code, formulas, and diagrams. Write `\{{` for literal braces beside live text. When an input is invalid, only the results that depend on it show “—”.

There are no lists, loops, dates, or live charts. Put fixed data in tables and compute only what the reader changes.

## Before you deliver

1. `validate` prints `ok`; treat warnings as mistakes.
2. Look at the rendered page once, at phone width too.
3. Give the user the HTML file. The **原稿 / Source** button inside it shows and downloads the Markdown.

Complete samples: `examples/`.
