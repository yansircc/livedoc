import { el, emptyNode, formatValue, text } from '../dom.js'
import { pairItems, setRich, tableColumns, tableRows } from '../renderData.js'

export function createDataEncodings({ reactive }) {
  const { isBinding, subscribe } = reactive
  return {
    table: section => {
      const columns = tableColumns(section)
      const rows = tableRows(section)
      const head = el('tr', {}, columns.map(column => el('th', { scope: 'col' }, [text(column)])))
      const body = el('tbody', {}, rows.map(row => el('tr', {}, row.map(cell => richNode('td', cell)))))
      if (rows.length === 0) {
        body.appendChild(el('tr', {}, [el('td', { colspan: Math.max(columns.length, 1) }, [emptyNode()])]))
      }
      const table = el('table', {}, [el('thead', {}, [head]), body])
      return el('div', { class: 'table-scroll', tabindex: '0', role: 'region', 'aria-label': '表格，可横向滚动' }, [table])
    },

    timeline: section => {
      const items = pairItems(section, 'date', 'text', 'textHtml')
      if (items.length === 0) return emptyNode()
      return el('ul', { class: 'timeline' }, items.map(({ label, body }) => el('li', {}, [
        el('span', { class: 'date' }, [text(label)]),
        richNode('span', body),
      ])))
    },

    definition: section => {
      const items = pairItems(section, 'term', 'def', 'defHtml')
      if (items.length === 0) return emptyNode()
      return el('dl', { class: 'report-dl' }, items.flatMap(({ label, body }) => [
        el('dt', {}, [text(label)]),
        richNode('dd', body),
      ]))
    },

    faq: section => {
      const items = pairItems(section, 'q', 'a', 'aHtml')
      if (items.length === 0) return emptyNode()
      return el('div', { class: 'faq' }, items.map(({ label, body }) => el('details', {}, [
        el('summary', {}, [text('Q: ' + label)]),
        richNode('div', body),
      ])))
    },

    stat: section => {
      const wrap = el('div', { class: 'stat-card' })
      if (section.label) wrap.appendChild(el('div', { class: 'stat-label' }, [text(section.label)]))
      const value = el('div', { class: 'stat-value' })
      wrap.appendChild(value)
      const update = next => { value.textContent = formatValue(next, section.format || 'plain') }
      if (isBinding(section.value)) subscribe(section.value.$bind, update)
      else update(section.value)
      return wrap
    },
  }
}

function richNode(tag, rich) {
  const node = document.createElement(tag)
  setRich(node, rich)
  return node
}
