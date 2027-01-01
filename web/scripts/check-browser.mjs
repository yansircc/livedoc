// End-to-end check in a real browser: renders with the built CLI, then reads
// and operates the pages the way a reader does.
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { basename, join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { withBrowserPage } from './browser.mjs'

const [bin, outArg] = process.argv.slice(2)
if (!bin || !outArg) {
  console.error('usage: node web/scripts/check-browser.mjs <livedoc> <out-dir>')
  process.exit(2)
}
const out = resolve(outArg)
const downloads = join(out, 'downloads')
rmSync(out, { recursive: true, force: true })
mkdirSync(downloads, { recursive: true })

const TOUR = 'testdata/tour.md'
const sources = [TOUR, ...readdirSync('examples').filter(name => name.endsWith('.md')).map(name => join('examples', name))]
const pages = Object.fromEntries(sources.map(source => {
  const page = join(out, `${basename(source, '.md')}.html`)
  execFileSync(bin, ['render', source, '-o', page, '--no-open'], { stdio: ['ignore', 'ignore', 'inherit'] })
  return [source, page]
}))

const failures = []
let checks = 0
let scope = ''
function check(name, ok, detail) {
  checks++
  if (!ok) failures.push(`${scope}: ${name}${detail === undefined ? '' : ` — ${JSON.stringify(detail)}`}`)
}
function same(name, actual, expected) {
  check(name, JSON.stringify(actual) === JSON.stringify(expected), { actual, expected })
}

// Visible text whose color is below 4.5:1 against what is painted behind it.
const LOW_CONTRAST = `(() => {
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
  const walker = document.createTreeWalker(document.querySelector('main'), NodeFilter.SHOW_TEXT)
  while (walker.nextNode()) {
    const node = walker.currentNode.parentElement
    if (!walker.currentNode.data.trim() || node.closest('svg, pre') || !node.checkVisibility()) continue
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

await withBrowserPage(pages[TOUR], async ({ send, sleep, events }) => {
  await send('Page.enable')
  await send('Network.enable')
  await send('Log.enable')
  await send('Browser.setDownloadBehavior', { behavior: 'allow', downloadPath: downloads })

  const run = async expression => {
    const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true, userGesture: true })
    if (exceptionDetails) throw new Error(`${scope}: ${exceptionDetails.exception?.description || exceptionDetails.text}`)
    return result.value
  }
  const until = async expression => {
    for (let i = 0; i < 60; i++) {
      if (await run(expression)) return true
      await sleep(25)
    }
    return false
  }
  const open = async (source, { width = 1280, dark = false, scripts = true, hash = '' } = {}) => {
    scope = `${source} @${width}${dark ? ' dark' : ''}${scripts ? '' : ' no scripts'}${hash && ' ' + hash}`
    await send('Emulation.setDeviceMetricsOverride', { width, height: 900, deviceScaleFactor: 1, mobile: width < 600 })
    await send('Emulation.setEmulatedMedia', { media: '', features: [{ name: 'prefers-color-scheme', value: dark ? 'dark' : 'light' }] })
    await send('Emulation.setScriptExecutionDisabled', { value: !scripts })
    await send('Page.navigate', { url: 'about:blank' })
    await until(`location.href === 'about:blank'`)
    events.length = 0
    await send('Page.navigate', { url: pathToFileURL(pages[source]).href + hash })
    await until(`location.protocol === 'file:' && document.readyState === 'complete'`)
  }
  const shoot = async (name, full = true) => {
    const { data } = await send('Page.captureScreenshot', { captureBeyondViewport: full })
    writeFileSync(join(out, `${name}.png`), Buffer.from(data, 'base64'))
  }
  const click = async selector => {
    const at = await run(`(() => {
      const node = document.querySelector(${JSON.stringify(selector)})
      node.scrollIntoView({ block: 'center' })
      const box = node.getBoundingClientRect()
      return { x: box.x + Math.min(box.width / 2, 40), y: box.y + box.height / 2 }
    })()`)
    for (const type of ['mousePressed', 'mouseReleased']) {
      await send('Input.dispatchMouseEvent', { type, ...at, button: 'left', clickCount: 1 })
    }
  }
  const retype = async (selector, text) => {
    await run(`(() => { const n = document.querySelector(${JSON.stringify(selector)}); n.focus(); n.select() })()`)
    if (text) await send('Input.insertText', { text })
    else {
      for (const type of ['keyDown', 'keyUp']) await send('Input.dispatchKeyEvent', { type, key: 'Backspace', code: 'Backspace', windowsVirtualKeyCode: 8 })
    }
  }
  const cells = () => run(`[...document.querySelectorAll('main > .table-scroll')[0].querySelectorAll('td:last-child')].map(n => n.textContent)`)
  const texts = () => run(`[...document.querySelectorAll('[data-live]')].map(n => n.textContent)`)

  // ─── every page, as it opens ────────────────────────────────────────────
  for (const source of sources) {
    for (const view of [{ width: 375 }, { width: 1280 }, { width: 375, dark: true }]) {
      await open(source, view)
      check('page does not scroll sideways', await run('document.documentElement.scrollWidth <= innerWidth'), await run('document.documentElement.scrollWidth'))
      same('text is readable', await run(LOW_CONTRAST), [])
      await shoot(`${basename(source, '.md')}-${view.width}${view.dark ? '-dark' : ''}`)
      const loaded = events.filter(event => event.method === 'Network.requestWillBeSent').map(event => event.params.request.url)
      same('nothing but the page is requested', loaded.filter(url => !/^(file|data):/.test(url)), [])
      same('no errors', events.filter(event => event.method === 'Runtime.exceptionThrown' || (event.method === 'Log.entryAdded' && event.params.entry.level === 'error')).map(event => event.params), [])
    }
  }

  // ─── live text ──────────────────────────────────────────────────────────
  await open(TOUR)
  const [amount, slider, discount, region, rush, name] = ['[data-input="0"]', '[data-input="0"][type=range]', '[data-input="1"]', '[data-input="2"]', '[data-input="3"]', '[data-input="4"]']
  const initial = await texts()
  same('defaults', await cells(), ['26.25', '12.5%', '10', '-13.13'])
  await run(`document.querySelector('${amount}').dispatchEvent(new Event('input', { bubbles: true }))`)
  same('the browser computes the same defaults', await texts(), initial)

  await retype(amount, '4')
  same('a typed value updates', await cells(), ['35.00', '12.5%', '10', '-35.00'])
  same('the slider follows', await run(`document.querySelector('${slider}').value`), '4')
  same('the heading and title follow', await run(`[document.querySelector('h1').textContent, document.title]`), ['语法全览 4 件', '语法全览 4 件'])
  await retype(amount, '5')
  same('an impossible result is not shown', await cells(), ['43.75', '12.5%', '10', '—'])

  await retype(amount, '99')
  same('an invalid input hides only what depends on it', await cells(), ['—', '12.5%', '10', '—'])
  same('the input is marked', await run(`[document.querySelector('${amount}').getAttribute('aria-invalid'), document.querySelector('.live-hint').textContent]`), ['true', '请输入 1..10 之间的数字；相关结果暂不显示'])
  await retype(discount, '')
  same('two invalid inputs', await cells(), ['—', '—', '10', '—'])
  await retype(amount, '2')
  same('one repaired, one still invalid', await cells(), ['—', '—', '10', '—'])
  await retype(discount, '50')
  same('both repaired', await cells(), ['10.00', '50%', '10', '-3.33'])
  same('marks are gone', await run(`document.querySelectorAll('[aria-invalid]').length + document.querySelector('.live-hint').textContent`), '0')

  await retype(amount, '99')
  await run(`(() => { const n = document.querySelector('${slider}'); n.value = 8; n.dispatchEvent(new Event('input', { bubbles: true })) })()`)
  same('the slider repairs its number field', await run(`[document.querySelector('${amount}').value, document.querySelectorAll('[aria-invalid]').length]`), ['8', 0])
  await run(`(() => { const n = document.querySelector('${region}'); n.selectedIndex = 2; n.dispatchEvent(new Event('input', { bubbles: true })) })()`)
  await click(rush)
  await retype(name, '<i>我</i>')
  same('choices, switches, and text', await run(`[...document.querySelectorAll('main > p')].find(p => p.textContent.includes('共')).innerHTML.replace(/<\\/?span[^>]*>/g, '')`), '&lt;i&gt;我&lt;/i&gt;：加急，共 95.00 元')
  same('example code stays as written', await run(`[...document.querySelectorAll('pre')].some(n => n.textContent.includes('{{数量}}'))`), true)

  // ─── tabs, folds, links ─────────────────────────────────────────────────
  const tabs = () => run(`[...document.querySelectorAll('.tabs > details')].map(n => n.open)`)
  same('the first tab is open', await tabs(), [true, false])
  const tops = await run(`[...document.querySelectorAll('.tabs summary')].map(n => Math.round(n.getBoundingClientRect().top))`)
  check('tabs share one row', tops[0] === tops[1], tops)
  await click('.tabs > details:nth-child(2) > summary')
  same('a click switches tabs', await tabs(), [false, true])
  await click('.tabs > details:nth-child(2) > summary')
  same('the open tab stays open', await tabs(), [false, true])
  await click('.tabs > details:nth-child(1) > summary')
  await click('main > p a[href^="#"]')
  same('a link opens the tab it points into', await tabs(), [false, true])
  await open(TOUR, { hash: '#' + encodeURIComponent('折叠里的标题') })
  check('an address opens the fold it points into', await run(`document.getElementById('折叠里的标题').checkVisibility()`))

  // ─── layout details ─────────────────────────────────────────────────────
  await open(TOUR)
  check('code is colored', await run(`getComputedStyle(document.querySelector('pre .ch-kd')).color !== getComputedStyle(document.querySelector('pre code')).color`))
  check('formulas are centered', await run(`(() => {
    const row = document.querySelector('.math-block math mrow').getBoundingClientRect(), box = document.querySelector('.math-block').getBoundingClientRect()
    return Math.abs(row.x + row.width / 2 - box.x - box.width / 2) < 4 })()`))
  check('a live value stays within its sentence', await run(`(() => {
    const n = document.querySelector('summary .live'), range = document.createRange(); range.selectNode(n.previousSibling)
    return n.getBoundingClientRect().left - range.getBoundingClientRect().right < 2 })()`))
  same('mindmap children keep their order', await run(`[...document.querySelectorAll('.tree-svg .depth-1')].sort((a, b) => a.getBoundingClientRect().y - b.getBoundingClientRect().y).map(n => n.textContent)`), ['功能', '质量'])
  check('sequence labels clear their arrows', await run(`[...document.querySelectorAll('.sequence-svg-message')].every(n =>
    n.querySelector('text').getBoundingClientRect().bottom <= n.querySelector('path').getBoundingClientRect().top + 1)`))

  // ─── the source ─────────────────────────────────────────────────────────
  for (const width of [375, 1280]) {
    await open(TOUR, { width })
    await click('.source-open')
    same('the preview is the source', await run(`document.querySelector('.source-preview[open] pre').textContent`), readFileSync(TOUR, 'utf8'))
    check('the preview fits', await run(`(() => { const b = document.querySelector('.source-preview').getBoundingClientRect(); return b.left >= 0 && b.right <= innerWidth && b.bottom <= innerHeight })()`))
    await shoot(`source-${width}`, false)
  }
  await click('.source-preview a')
  const saved = join(downloads, 'tour.md')
  for (let i = 0; i < 60 && !existsSync(saved); i++) await sleep(50)
  check('the download is the source, byte for byte', existsSync(saved) && readFileSync(saved).equals(readFileSync(TOUR)))
  await click('.source-preview button')
  check('the preview closes', await run(`!document.querySelector('.source-preview').open`))

  // ─── paper, and no scripts ──────────────────────────────────────────────
  await open(TOUR)
  await send('Emulation.setEmulatedMedia', { media: 'print' })
  same('print shows every fold and tab', await run(`[...document.querySelectorAll('main details > :not(summary)')].filter(n => n.getBoundingClientRect().height === 0).length`), 0)
  same('print clips nothing', await run(`[...document.querySelectorAll('.table-scroll, .math-block, pre')].filter(n => n.closest('dialog') === null && getComputedStyle(n).overflowX !== 'visible').length`), 0)
  await send('Emulation.setEmulatedMedia', { media: '' })
  const { data } = await send('Page.printToPDF', { printBackground: true })
  writeFileSync(join(out, 'tour.pdf'), Buffer.from(data, 'base64'))

  await open(TOUR, { scripts: false })
  same('without scripts the text is complete', await cells(), ['26.25', '12.5%', '10', '-13.13'])
  same('without scripts controls are inert', await run(`[document.querySelector('.live-inputs').disabled, document.querySelector('.source-open').checkVisibility()]`), [true, false])
  same('diagrams are static', await run(`document.querySelectorAll('.diagram-block svg').length`), 6)
  await shoot('tour-no-scripts')
  await send('Emulation.setScriptExecutionDisabled', { value: false })
})

if (failures.length) {
  console.error(failures.join('\n'))
  console.error(`browser check: ${failures.length} of ${checks} failed`)
  process.exit(1)
}
console.log(`browser check ok (${checks} checks, ${sources.length} pages); screenshots in ${out}`)
