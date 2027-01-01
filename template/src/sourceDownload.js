// The report carries its own source, so the JSON button never depends on a
// neighbouring file. Operator modules are files of their own and are not part
// of the JSON; the button says so.
export function installSourceDownload(link, slot, doc) {
  const source = indentJSON(slot.textContent)
  link.href = URL.createObjectURL(new Blob([source], { type: 'application/json' }))
  const modules = doc.runtime?.operators?.length || 0
  link.title = '下载本报告的源 JSON'
  if (modules > 0) {
    link.textContent = `JSON（不含 ${modules} 个计算模块）`
    link.title = '仅下载 JSON。完整还原计算模块：llm-report-html extract report.html --with-runtime -o project/'
  }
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
