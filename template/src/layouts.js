import { el, text } from './dom.js'

export function createLayouts(renderSection) {
  return {
    accordion: section => {
      const details = el('details', section.open ? { open: '' } : {})
      details.appendChild(el('summary', {}, [text(section.summary || 'Details')]))
      const body = el('div', { class: 'report-body' })
      appendSections(body, section.sections, renderSection)
      details.appendChild(body)
      return details
    },

    tabs: section => {
      const headers = el('div', { class: 'tab-headers' })
      const panels = el('div', { class: 'tab-panels' })
      ;(section.items || []).forEach((item, index) => {
        const label = item.label || `Tab ${index + 1}`
        const panel = el('div', { class: 'tab-panel', 'data-label': label })
        appendSections(panel, item.sections, renderSection)
        const button = el('button', { class: 'tab-header', type: 'button' }, [text(label)])
        button.onclick = () => activateTab(panel)
        headers.appendChild(button)
        panels.appendChild(panel)
      })
      const wrap = el('div', { class: 'tabs' }, [headers, panels])
      if (panels.firstElementChild) activateTab(panels.firstElementChild)
      return wrap
    },

    columns: section => {
      const items = section.items || []
      const wrap = el('div', { class: 'columns', style: `--n:${items.length}` })
      for (const item of items) {
        const column = el('div', { class: 'column' })
        appendSections(column, item.sections, renderSection)
        wrap.appendChild(column)
      }
      return wrap
    },

    aside: section => {
      const aside = el('aside', { class: 'report-aside' })
      const body = el('div', { class: 'report-body' })
      if (section.title) body.appendChild(el('div', { class: 'report-aside-title' }, [text(section.title)]))
      appendSections(body, section.sections, renderSection)
      aside.appendChild(body)
      return aside
    },
  }
}

// Make a node visible by opening every fold and tab around it.
export function revealNode(node) {
  for (let parent = node; parent; parent = parent.parentElement) {
    if (parent.tagName === 'DETAILS') parent.open = true
    else if (parent.classList.contains('tab-panel')) activateTab(parent)
  }
}

function activateTab(panel) {
  const panels = panel.parentElement
  const headers = panels.previousElementSibling
  ;[...panels.children].forEach((candidate, index) => {
    const active = candidate === panel
    candidate.classList.toggle('active', active)
    headers.children[index].classList.toggle('active', active)
    headers.children[index].setAttribute('aria-pressed', String(active))
  })
}

function appendSections(parent, sections = [], renderSection) {
  for (const section of sections || []) {
    const node = renderSection(section)
    if (node) parent.appendChild(node)
  }
}
