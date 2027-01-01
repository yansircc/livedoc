import '../styles/main.scss'
import { CATALOG } from '../generated/catalog.js'
import { createDiagramPalette } from '../diagramPalette.js'
import { createEncodings } from '../encodings.js'
import { createLayouts, revealNode } from '../layouts.js'
import { installPrintExpansion } from '../printing.js'
import { createSectionRenderer } from '../sectionRenderer.js'
import { installSourceDownload } from '../sourceDownload.js'

const root = document.getElementById('root')
const data = readReportData(document.getElementById('report-render-data'))
const reactive = globalThis.LRH_REACTIVE || staticReactive()
const diagramRenderers = globalThis.LRH_DIAGRAMS || {}

document.title = data.title || 'Report'
reactive.initReactive(data)

const encodings = createEncodings({
  diagramPalette: createDiagramPalette(),
  diagramRenderers,
  reactive,
})

const { renderDocument } = createSectionRenderer({
  catalog: CATALOG,
  encodings,
  createLayouts,
  reactive,
})

renderDocument(data, root)
installTOC(root)
installAnchors()
installPrintExpansion(root)
installSourceDownload(document.querySelector('.source-json-link'), document.getElementById('report-data'), data)

function readReportData(node) {
  try {
    return JSON.parse(node.textContent)
  } catch {
    return {
      title: 'Empty Report',
      sections: [{
        type: 'callout',
        kind: 'info',
        text: 'No data filled. Use `llm-report-html render data.json -o out.html`.',
        render: {
          html: '<p>No data filled. Use <code>llm-report-html render data.json -o out.html</code>.</p>\n',
        },
      }],
    }
  }
}

function installTOC(host) {
  let nav = null
  let scheduled = false
  const observer = new MutationObserver(records => {
    if (records.some(record => !record.target.closest?.('.report-toc'))) schedule()
  })
  const schedule = () => {
    if (scheduled) return
    scheduled = true
    queueMicrotask(() => {
      scheduled = false
      rebuild()
    })
  }
  const rebuild = () => {
    const headings = [...host.querySelectorAll('h2,h3,h4')]
      .filter(heading => !heading.closest('.report-toc'))
    if (headings.length < 2) {
      if (nav) nav.remove()
      nav = null
      return
    }
    ensureHeadingIDs(headings)
    if (!nav) {
      nav = createTOC()
      insertTOC(host, nav)
    }
    renderTOC(nav, headings)
  }
  rebuild()
  observer.observe(host, { childList: true, subtree: true, characterData: true })
}

function insertTOC(host, nav) {
  const meta = host.querySelector('.report-meta')
  if (meta) {
    meta.after(nav)
    return
  }
  const title = host.querySelector('h1')
  if (title) title.after(nav)
  else host.prepend(nav)
}

function createTOC() {
  const nav = document.createElement('nav')
  nav.className = 'report-toc'
  nav.setAttribute('aria-label', '目录')
  const details = document.createElement('details') // folded: the report starts with its content
  const summary = document.createElement('summary')
  summary.textContent = '目录'
  details.append(summary, document.createElement('ol'))
  nav.appendChild(details)
  return nav
}

function renderTOC(nav, headings) {
  nav.querySelector('ol').replaceChildren(...headings.map(heading => {
    const item = document.createElement('li')
    item.className = `toc-${heading.tagName.toLowerCase()}`
    const link = document.createElement('a')
    link.href = `#${heading.id}`
    link.textContent = heading.textContent || heading.id
    item.appendChild(link)
    return item
  }))
}

// Every in-page link, and the address the report was opened with, must land on
// a visible target even when it sits inside a closed fold or an inactive tab.
function installAnchors() {
  const target = hash => {
    try {
      return document.getElementById(decodeURIComponent(hash.slice(1)))
    } catch {
      return null
    }
  }
  const reveal = hash => {
    const node = hash.length > 1 ? target(hash) : null
    if (!node) return
    revealNode(node)
    node.scrollIntoView()
  }
  document.addEventListener('click', event => {
    const link = event.target.closest?.('a[href^="#"]')
    const node = link && target(link.getAttribute('href'))
    if (node) revealNode(node) // the browser scrolls afterwards
  })
  window.addEventListener('hashchange', () => reveal(location.hash))
  reveal(location.hash)
}

function ensureHeadingIDs(headings) {
  const used = new Set()
  for (const heading of headings) {
    let id = heading.id
    if (!id || used.has(id)) {
      id = uniqueID(slug(heading.textContent) || 'section', used)
      heading.id = id
    }
    used.add(id)
  }
}

function uniqueID(base, used) {
  let id = base
  let index = 2
  while (used.has(id) || document.getElementById(id)) {
    id = `${base}-${index}`
    index++
  }
  return id
}

function slug(value) {
  return String(value || '').toLowerCase().replace(/[^\w\u4e00-\u9fa5]+/g, '-').replace(/^-|-$/g, '')
}

function staticReactive() {
  const inactive = () => { throw new Error('reactive runtime not loaded') }
  return {
    initReactive() {},
    getCell: inactive,
    getCellSpec: inactive,
    setCell: inactive,
    subscribe: inactive,
    isBinding(value) {
      return !!(value && typeof value === 'object' && typeof value.$bind === 'string')
    },
  }
}
