// End-to-end check in a real browser: renders with the built CLI, then drives
// the reports through trusted mouse/keyboard events.
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { basename, join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { withBrowserPage } from './lib/browser-smoke.mjs'

const [bin, outArg] = process.argv.slice(2)
if (!bin || !outArg) {
  console.error('usage: node template/scripts/check-interactions.mjs <llm-report-html> <out-dir>')
  process.exit(2)
}
const outDir = resolve(outArg)
const downloads = join(outDir, 'downloads')
rmSync(outDir, { recursive: true, force: true })
mkdirSync(downloads, { recursive: true })

const failures = []
let checks = 0
let scope = ''
function check(name, ok, detail = '') {
  checks++
  if (!ok) failures.push(`${scope}: ${name}${detail === '' ? '' : ` — ${JSON.stringify(detail)}`}`)
}

// Text nodes whose color is below 4.5:1 against the nearest opaque background.
const CONTRAST = `(() => {
  const canvas = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
  const paint = colors => {
    canvas.clearRect(0, 0, 1, 1)
    for (const color of colors) { canvas.fillStyle = color; canvas.fillRect(0, 0, 1, 1) }
    return [...canvas.getImageData(0, 0, 1, 1).data].slice(0, 3)
  }
  const luminance = rgb => {
    const [r, g, b] = rgb.map(v => (v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  const low = new Set()
  const walker = document.createTreeWalker(document.getElementById('root'), NodeFilter.SHOW_TEXT)
  while (walker.nextNode()) {
    const node = walker.currentNode.parentElement
    if (!walker.currentNode.data.trim() || node.closest('svg') || !node.checkVisibility()) continue
    const layers = ['#fff']
    const chain = []
    for (let n = node; n; n = n.parentElement) chain.unshift(getComputedStyle(n).backgroundColor)
    layers.push(...chain)
    const back = luminance(paint(layers))
    const front = luminance(paint([...layers, getComputedStyle(node).color]))
    const ratio = (Math.max(back, front) + 0.05) / (Math.min(back, front) + 0.05)
    if (ratio < 4.5) low.add(node.tagName + '.' + node.className + ' ' + ratio.toFixed(2))
  }
  return [...low]
})()`

const officialReports = ['recipes', 'examples'].flatMap(dir => readdirSync(dir)
  .filter(name => name.endsWith('.json') && name !== 'validation-errors.json')
  .map(name => join(dir, name)))

function render(source) {
  const html = join(outDir, `${source.replaceAll('/', '-').replace(/\.json$/, '')}.html`)
  execFileSync(bin, ['render', source, '-o', html, '--no-open'], { stdio: ['ignore', 'ignore', 'inherit'] })
  return html
}

const pages = Object.fromEntries([
  ...officialReports, 'template/fixtures/dynamic/report.json', 'template/fixtures/layout.json',
].map(source => [source, render(source)]))

await withBrowserPage(Object.values(pages)[0], async ({ send, sleep, events }) => {
  await send('Page.enable')
  await send('Browser.setDownloadBehavior', { behavior: 'allow', downloadPath: downloads })

  const page = {
    async open(source, { width = 1280, dark = false, media = '' } = {}) {
      scope = `${source} @${width}${dark ? ' dark' : ''}`
      await send('Emulation.setDeviceMetricsOverride', { width, height: 900, deviceScaleFactor: 1, mobile: false })
      await page.media(media, dark)
      events.length = 0
      await send('Page.navigate', { url: pathToFileURL(pages[source]).href })
      await page.until(`document.readyState === 'complete' && !!document.querySelector('#root > *')`)
      check('no uncaught exceptions', !events.some(e => e.method === 'Runtime.exceptionThrown'))
    },
    media: (media, dark) => send('Emulation.setEmulatedMedia', {
      media, features: [{ name: 'prefers-color-scheme', value: dark ? 'dark' : 'light' }],
    }),
    async eval(expression) {
      const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
      if (exceptionDetails) throw new Error(`${scope}: ${expression}\n${exceptionDetails.exception?.description}`)
      return result.value
    },
    async until(expression) {
      for (let i = 0; i < 100; i++) {
        if (await page.eval(expression).catch(() => false)) return
        await sleep(50)
      }
      throw new Error(`${scope}: timed out waiting for ${expression}`)
    },
    async click(target) {
      const point = await page.eval(`(() => {
        const node = ${target}
        node.scrollIntoView({ block: 'center' })
        const r = node.getBoundingClientRect()
        return { x: r.x + r.width / 2, y: r.y + r.height / 2 }
      })()`)
      for (const type of ['mousePressed', 'mouseReleased']) {
        await send('Input.dispatchMouseEvent', { type, ...point, button: 'left', clickCount: 1 })
      }
      await sleep(60)
    },
    async type(id, value) {
      await page.click(`document.getElementById('${id}')`)
      await page.eval(`document.activeElement.select()`)
      if (value === '') await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Backspace', code: 'Backspace', windowsVirtualKeyCode: 8 })
      else await send('Input.insertText', { text: value })
      await sleep(60)
    },
    texts: selector => page.eval(`[...document.querySelectorAll(${JSON.stringify(selector)})].map(n => n.textContent)`),
  }
  const same = (name, got, want) => check(name, JSON.stringify(got) === JSON.stringify(want), { got, want })

  // Every shipped report opens cleanly at desktop and phone width.
  for (const source of officialReports) {
    for (const width of [1280, 375]) {
      await page.open(source, { width })
      same('no error nodes', await page.texts('.report-error'), [])
      check('page does not scroll sideways', await page.eval('document.documentElement.scrollWidth <= innerWidth'))
      const jsonOnly = JSON.parse(readFileSync(source, 'utf8')).runtime === undefined
      check('download label mentions modules iff present', (await page.texts('.source-json-link'))[0].includes('计算模块') === !jsonOnly)
    }
  }

  await page.open('recipes/calculator.json')
  const stats = () => page.texts('.stat-value')
  same('initial tax', await stats(), ['¥300,000', '¥43,080', '¥316,920', '12.0%'])
  await page.type('cell-income', '100000')
  same('tax after typing income', await stats(), ['¥40,000', '¥1,480', '¥98,520', '1.5%'])
  await page.type('cell-deduction', '100000')
  same('tax after typing deduction', await stats(), ['¥0', '¥0', '¥100,000', '0.0%'])

  await page.open('recipes/filtered-list.json')
  const names = () => page.texts('#root ol:not(.report-toc ol) > li')
  same('initial candidates', await names(), ['Alice — 92 分', 'Bob — 78 分', 'Dan — 88 分', 'Eve — 71 分'])
  await page.type('cell-min_score', '90')
  same('filtered candidates', await names(), ['Alice — 92 分'])
  await page.type('cell-min_score', '100')
  same('no candidates', await names(), [])
  same('empty state', await page.texts('.report-empty'), ['暂无内容'])
  await page.type('cell-min_score', '0')
  same('candidates return', (await names()).length, 6)
  check('summary counts', (await page.texts('.callout.success'))[0].includes('6 人达到 0 分以上'))
  await page.click(`document.getElementById('cell-show_summary')`)
  same('summary hidden', await page.texts('.callout.success'), [])
  await page.click(`document.getElementById('cell-show_summary')`)
  same('summary shown', (await page.texts('.callout.success')).length, 1)

  const dynamic = 'template/fixtures/dynamic/report.json'
  const MARKUP = '<img src=x onerror=alert(1)> **不加粗** </script><!--'
  await page.open(dynamic)
  const collections = () => page.eval(`(() => {
    const t = (root, s) => [...root.querySelectorAll(s)].map(n => n.textContent)
    const d = document
    return {
      list: [...d.querySelectorAll('#root > .reactive-section > ol > li')].map(n => n.firstChild.textContent),
      nested: t(d, '#root > .reactive-section > ol > li > ol > li > ol > li'),
      rows: [...d.querySelector('table').tBodies[0].rows].map(r => [...r.cells].map(c => c.textContent)),
      head: t(d.querySelector('table'), 'th'),
      timeline: t(d.querySelector('.timeline'), 'li > span'),
      definition: t(d.querySelector('.report-dl'), 'dt, dd'),
      faq: t(d.querySelector('.faq'), 'summary, details > div'),
    }
  })()`)
  same('bound collections', await collections(), {
    list: [MARKUP, '第 2 项'], nested: ['孙项'],
    rows: [['第 1 行', '1', 'true', ''], [MARKUP, '2', 'false', '']],
    head: ['名称', '数量', '有效', '备注'],
    timeline: ['D1', MARKUP, 'D2', '事件 2'],
    definition: ['T1', MARKUP, 'T2', '定义 2'],
    faq: ['Q: Q1', MARKUP, 'Q: Q2', '回答 2'],
  })
  check('bound data never becomes markup', await page.eval(`!document.querySelector('#root img')`))
  same('static Markdown survives', (await page.texts('#root strong')), ['静态列表', '静态嵌套', '静态表格', '静态时间线', '静态定义', '静态回答'])
  same('null cell is blank', await page.eval(`document.querySelectorAll('table')[1].tBodies[0].rows[1].cells[0].textContent`), '')
  same('shape errors are explicit', (await page.texts('.report-error')).length, 1)

  await page.click(`document.querySelector('.faq summary')`)
  await page.type('cell-count', '3')
  check('TOC does not unfold by itself on updates', !await page.eval(`document.querySelector('.report-toc details').open`))
  check('open FAQ stays open across updates', await page.eval(`document.querySelector('.faq details').open`))
  same('collections grow', (await collections()).rows.length, 3)
  same('every branch of a shared dependency updates', await stats(), ['4', '5', '9'])
  await page.type('cell-count', '0')
  same('each surface has an empty state', (await page.texts('.report-empty')).length, 6)
  same('empty table keeps its header', await page.texts('#root > .reactive-section:has(table) th'), ['名称', '数量', '有效', '备注', '列 甲', '数'])
  await page.type('cell-name', '<i>乙</i>')
  const named = await page.eval(`document.body.innerHTML.includes('<i>')`)
  check('typed text stays text in Markdown, headers and code', !named)
  same('code template', await page.texts('pre code'), ['name = <i>乙</i>'])

  const expected = join(outDir, 'expected.json')
  execFileSync(bin, ['extract', pages[dynamic], '-o', expected])
  await page.click(`document.querySelector('.source-json-link')`)
  same('inline preview matches extracted UTF-8 source', await page.eval("document.querySelector('.source-preview[open] pre').textContent"), readFileSync(expected, 'utf8'))
  await page.click(`document.querySelector('.source-preview a')`)
  await page.click(`document.querySelector('.source-preview button')`)
  check('dismiss preview', await page.eval("!document.querySelector('.source-preview').open"))
  const file = join(downloads, `${basename(pages[dynamic], '.html')}.json`)
  for (let i = 0; i < 60 && !existsSync(file); i++) await sleep(50)
  check('JSON button downloads the embedded source', existsSync(file) && readFileSync(file, 'utf8') === readFileSync(expected, 'utf8'))

  const layout = 'template/fixtures/layout.json'
  await page.open(layout)
  const metrics = await page.eval(`(() => {
    const px = (s, p = 'fontSize') => parseFloat(getComputedStyle(document.querySelector(s))[p])
    return { body: px('#root > div > p'), h1: px('h1'), h2: px('h2'), h3: px('h3'),
      measure: document.querySelector('#root > div > p').getBoundingClientRect().width / px('#root > div > p') }
  })()`)
  check('body text is 16px with descending headings', metrics.body === 16 && metrics.h1 > metrics.h2 && metrics.h2 > metrics.h3 && metrics.h3 > 16, metrics)
  check('line length is bounded', metrics.measure <= 42.01, metrics.measure)

  const visible = text => page.eval(`[...document.querySelectorAll('#root h3, #root p, #root div')]
    .filter(n => n.textContent === ${JSON.stringify(text)}).some(n => n.checkVisibility() && n.getBoundingClientRect().height > 0)`)
  check('target starts hidden', !await visible('藏在标签页里'))
  check('TOC starts folded', !await page.eval(`document.querySelector('.report-toc details').open`))
  await page.click(`document.querySelector('.report-toc summary')`)
  check('TOC unfolds on click', await page.eval(`document.querySelector('.report-toc a').checkVisibility()`))
  await page.click(`[...document.querySelectorAll('.report-toc a')].find(a => a.textContent === '藏在标签页里')`)
  check('TOC link reveals a folded target', await visible('藏在标签页里') && await page.eval(`(() => {
    const top = document.getElementById('藏在标签页里').getBoundingClientRect().top
    return top >= 0 && top < innerHeight
  })()`))
  await page.click(`document.querySelector('.tab-header')`)
  check('tabs switch', await visible('甲内容') && !await visible('藏在标签页里'))

  for (const width of [375, 768]) {
    await page.open(layout, { width })
    check('page does not scroll sideways', await page.eval('document.documentElement.scrollWidth <= innerWidth'))
    for (const selector of ['.table-scroll', '.diagram-block', '#root pre']) {
      check(`${selector} scrolls inside itself`, await page.eval(`(() => {
        const n = document.querySelector('${selector}')
        return n.scrollWidth > n.clientWidth && ['auto', 'scroll'].includes(getComputedStyle(n).overflowX)
      })()`))
    }
  }

  for (const dark of [false, true]) {
    await page.open(layout, { dark })
    same('readable contrast', await page.eval(CONTRAST), [])
    const before = await page.eval(`document.querySelectorAll('details[open]').length`)
    await page.media('print', dark)
    await page.until(`!document.querySelector('#root details:not([open])')`)
    for (const text of ['甲内容', '藏在标签页里', '深处内容', '答案内容']) check(`prints ${text}`, await visible(text))
    check('prints on white', await page.eval(`getComputedStyle(document.getElementById('root')).backgroundColor`) === 'rgb(255, 255, 255)')
    same('print contrast', await page.eval(CONTRAST), [])
    await page.media('', dark)
    await page.until(`document.querySelectorAll('details[open]').length === ${before}`)
    const pdf = await send('Page.printToPDF', { printBackground: true, preferCSSPageSize: true })
    writeFileSync(join(outDir, `layout-${dark ? 'dark' : 'light'}.pdf`), Buffer.from(pdf.data, 'base64'))
    same('folds are restored after printing', await page.eval(`document.querySelectorAll('details[open]').length`), before)
  }
})

if (failures.length > 0) {
  console.error(`interaction check failed (${failures.length}/${checks}):`)
  for (const failure of failures) console.error(`- ${failure}`)
  process.exit(1)
}
console.log(`interaction-check ok (${checks} checks, ${Object.keys(pages).length} reports)`)
