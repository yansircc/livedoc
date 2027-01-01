// The report carries its own source, so the JSON button never depends on a
// neighbouring file. Operator modules are files of their own and are not part
// of the JSON; the button says so.
export function installSourceDownload(button, slot, doc) {
  const dialog = document.querySelector('.source-preview')
  const download = dialog.querySelector('a')
  const modules = doc.runtime?.operators?.length || 0
  button.title = '查看源 JSON'
  if (modules > 0) button.textContent = `JSON（不含 ${modules} 个计算模块）`

  // Display Unicode in the current document. Some mobile viewers guess the
  // encoding when navigating to a standalone Blob, even for valid UTF-8.
  button.addEventListener('click', () => {
    if (!download.hasAttribute('href')) {
      const source = indentJSON(slot.textContent)
      dialog.querySelector('pre').textContent = source
      download.href = URL.createObjectURL(new Blob([source], { type: 'application/json;charset=utf-8' }))
    }
    dialog.showModal()
  })
}

// Re-indent without parsing: JSON.parse would round large numbers and drop
// duplicate keys. Matches Go's json.Indent, i.e. `extract` output.
export function indentJSON(source) {
  let depth = 0
  const newline = () => '\n' + '  '.repeat(depth)
  const body = source.replace(/"(?:\\.|[^"\\])*"|\s+|\{\s*\}|\[\s*\]|[{}[\],:]/g, token => {
    switch (token[0]) {
      case '{':
      case '[':
        if (token.length > 1) return token[0] + token.at(-1)
        depth++
        return token + newline()
      case '}':
      case ']':
        depth--
        return newline() + token
      case ',':
        return token + newline()
      case ':':
        return ': '
      case '"':
        return token
      default:
        return ''
    }
  })
  return body + '\n'
}
