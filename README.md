# LiveDoc

Write one Markdown file, get one HTML file. It reads well on a phone, prints, works offline, and keeps its own source. When you want, its text recalculates as the reader changes an input.

```
doc.md  →  livedoc render  →  doc.html  →  livedoc extract  →  doc.md
```

Ordinary Markdown is a complete document. One extra fence, `live`, makes parts of it respond:

````markdown
# 三个人吃饭，每人 {{每人 : 0.00}} 元

```live
input 总价 "账单（元）" = 268 in 0..
input 人数 = 3 in 1..20 step 1
input 服务费 = 10% in 0%..20% step 1%

每人 = 总价 * (1 + 服务费) / 人数

test round(每人, 2) == 98.27
```

含服务费共 {{总价 * (1 + 服务费) : 0.00}} 元，{{if 每人 > 100 then "有点贵" else "还行"}}。
````

The defaults are computed when the page is made, so the text is complete even without JavaScript. Full syntax: [`skill/SKILL.md`](skill/SKILL.md).

Try [朱元璋为什么要重写父母的碑文？](examples/zhu-yuanzhang.md) to see how a reader can switch between two historical texts and compare the wording.

## Build and install

You need Go 1.22+, Node.js 22+ with npm, and make. Chrome, Chromium, or Edge is only needed for `make test`.

```bash
git clone https://github.com/yansircc/livedoc.git && cd livedoc
make                                              # builds dist/skill
mkdir -p ~/.claude/skills
ln -s "$PWD/dist/skill" ~/.claude/skills/livedoc  # as an Agent skill
make install                                      # or only the CLI, to ~/.local/bin
```

`dist/skill` holds `SKILL.md`, sample documents, and a self-contained `bin/livedoc` for the platform it was built on. Readers need only a current browser.

## Use

```bash
livedoc validate doc.md            # problems as doc.md:12: message
livedoc render doc.md -o doc.html  # without -o: a temporary file, opened at once
livedoc extract doc.html -o doc.md # the original, byte for byte
```

All three read stdin when no file is given. Exit status: 0 success, 1 a problem in the document or a file, 2 a wrong command line. Nothing is written when a document has problems.

Local images are embedded in the page, but the extracted Markdown still refers to them by path. Keep the image files if you plan to edit and render again.

## Migrating from llm-report-html

LiveDoc 1.0 accepts Markdown. It does not read the earlier report format. Existing HTML pages still open on their own. To recover an older project use the previous CLI to extract it, then rewrite its content in Markdown. Replace any skill links pointing at the old checkout.

## How it works

Go parses the Markdown and writes finished HTML: highlighted code, MathML formulas, SVG diagrams, and default values are all static. The live language is one JavaScript evaluator, run by an embedded engine when the page is made and by the browser when a reader changes an input. A plain text page adds about 25 KB. It needs no network to render. Readers can still follow external links.

Checks happen before anything is written: names, types, circular definitions, and the cost of a recalculation. What can still fail in the browser is arithmetic, such as dividing by zero; the affected results then show “—”.

Contributor guide: [`CLAUDE.md`](CLAUDE.md). License: MIT.
