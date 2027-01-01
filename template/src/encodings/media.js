import { el, errorNode, text } from '../dom.js'

export function createMediaEncodings({ diagramPalette, diagramRenderers }) {
  return {
    diagram: section => {
      const wrap = el('div', { class: `diagram-block diagram-${section.kind || 'unknown'}`, tabindex: '0' })
      const renderer = diagramRenderers[section.kind]
      if (!renderer) {
        wrap.appendChild(errorNode(`diagram: unknown kind "${section.kind}"`))
        return wrap
      }
      const svg = renderer(section, diagramPalette)
      // CSS shrinks a diagram only down to a legible share of this width and
      // scrolls the block beyond that.
      svg.style.setProperty('--natural-width', `${svg.getAttribute('width')}px`)
      wrap.appendChild(svg)
      return wrap
    },

    image: section => {
      const figure = el('figure')
      figure.appendChild(el('img', {
        src: section.src,
        alt: section.alt || '',
      }))
      if (section.caption) {
        figure.appendChild(el('figcaption', {}, [text(section.caption)]))
      }
      return figure
    },
  }
}
