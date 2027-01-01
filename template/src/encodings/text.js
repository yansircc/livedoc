import { el, emptyNode, slug, text } from '../dom.js'
import { listItems, setRich, setTrustedHTML, trustedHTMLBlock } from '../renderData.js'

export function createTextEncodings() {
  return {
    heading: section => {
      const tag = `h${Math.min(Math.max(section.level || 2, 1), 4)}`
      return el(tag, { id: slug(section.text) }, [text(String(section.text ?? ''))])
    },

    paragraph: section => trustedHTMLBlock(section, 'html'),

    quote: section => {
      const block = el('blockquote')
      block.appendChild(trustedHTMLBlock(section, 'textHtml', 'p'))
      if (section.by) block.appendChild(el('footer', {}, [text('— ' + section.by)]))
      return block
    },

    code: section => {
      const pre = el('pre', { class: 'code-block' })
      const classes = ['ch-chroma']
      if (section.lang) classes.push(`lang-${section.lang}`)
      const code = el('code', { class: classes.join(' ') })
      setTrustedHTML(code, section, 'html')
      pre.appendChild(code)
      return pre
    },

    math: section => {
      const block = el('div', { class: 'math-block' })
      setTrustedHTML(block, section, 'html')
      return block
    },

    divider: () => el('hr'),

    list: section => {
      const items = listItems(section)
      return items.length === 0 ? emptyNode() : renderList(items, section.ordered ? 'ol' : 'ul')
    },

    callout: section => {
      const node = el('div', { class: `callout ${section.kind || 'info'}` })
      if (section.title) node.appendChild(el('div', { class: 'callout-title' }, [text(String(section.title))]))
      node.appendChild(trustedHTMLBlock(section, 'html'))
      return node
    },
  }
}

function renderList(items, tag) {
  return el(tag, {}, items.map(({ body, children }) => {
    const li = document.createElement('li')
    setRich(li, body)
    if (children.length > 0) li.appendChild(renderList(children, tag))
    return li
  }))
}
