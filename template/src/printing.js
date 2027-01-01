// Paper has no folds: open every <details> while printing, then restore what
// the reader had. Tabs and colors are handled by print CSS.
//
// beforeprint covers browsers whose print media query does not fire change
// events; the media query covers print emulation. `opened` makes both idempotent.
export function installPrintExpansion(root) {
  let opened = null
  const expand = () => {
    if (opened) return
    opened = [...root.querySelectorAll('details:not([open])')]
    for (const details of opened) details.open = true
  }
  const restore = () => {
    for (const details of opened || []) details.open = false
    opened = null
  }
  const media = window.matchMedia('print')
  media.addEventListener('change', () => media.matches ? expand() : restore())
  window.addEventListener('beforeprint', expand)
  window.addEventListener('afterprint', restore)
  if (media.matches) expand()
}
