// A write-only SVG element: diagrams are laid out at render time, outside any
// browser, and leave as markup.
export class SvgNode {
  constructor(tag, attrs = {}) {
    this.tag = tag
    this.attrs = new Map()
    this.children = []
    for (const [key, value] of Object.entries(attrs)) {
      if (value !== undefined && value !== null) this.setAttribute(key, value)
    }
  }

  setAttribute(key, value) { this.attrs.set(key, String(value)) }
  appendChild(child) { this.children.push(child) }
  set textContent(value) { this.children = [String(value)] }

  toString() {
    const attrs = [...this.attrs].map(([key, value]) => ` ${key}="${escapeXML(value)}"`).join('')
    const body = this.children.map(child => typeof child === 'string' ? escapeXML(child) : child.toString()).join('')
    return `<${this.tag}${attrs}>${body}</${this.tag}>`
  }
}

export function escapeXML(value) {
  return String(value).replace(/[&<>"]/g, char => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[char])
}
