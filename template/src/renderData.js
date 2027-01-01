// A renderable text is exactly one of:
//   { html }  trusted HTML precompiled by the Go renderer from static Markdown
//   { text }  runtime data, always inserted as plain text
// Encodings only see this shape, so a bound array can never reach innerHTML and
// every collection surface supports binding the same way.

export function trustedHTMLBlock(owner, key, tag = 'div') {
  const node = document.createElement(tag)
  setRich(node, trusted(owner, key))
  return node
}

export function setTrustedHTML(node, owner, key) {
  setRich(node, trusted(owner, key))
}

export function setRich(node, rich) {
  if (rich.html !== undefined) node.innerHTML = rich.html
  else node.textContent = rich.text
}

// list → [{ body, children }]
export function listItems(section) {
  const fromStatic = item => ({
    body: trusted(item, 'html'),
    children: (item.render.children || []).map(fromStatic),
  })
  const fromData = (item, path) => {
    if (isScalar(item)) return { body: plain(item, path), children: [] }
    if (!isRecord(item)) throw new Error(`${path} must be text or {text, children}`)
    const children = item.children ?? []
    return { body: plain(item.text, `${path}.text`), children: mapArray(children, `${path}.children`, fromData) }
  }
  return collect(section, 'items', section.render?.items, fromStatic, fromData)
}

// timeline / definition / faq → [{ label, body }]
export function pairItems(section, labelKey, bodyKey, htmlKey) {
  const fromStatic = item => ({ label: item[labelKey], body: trusted(item, htmlKey) })
  const fromData = (item, path) => {
    if (!isRecord(item)) throw new Error(`${path} must be {${labelKey}, ${bodyKey}}`)
    return {
      label: plain(item[labelKey], `${path}.${labelKey}`).text,
      body: plain(item[bodyKey], `${path}.${bodyKey}`),
    }
  }
  return collect(section, 'items', section.render?.items, fromStatic, fromData)
}

// table → [[body]]
export function tableRows(section) {
  const fromStatic = row => row.map(html => ({ html }))
  const fromData = (row, path) => mapArray(row, path, (cell, cellPath) => cell === null ? { text: '' } : plain(cell, cellPath))
  return collect(section, 'rows', section.render?.rowsHtml, fromStatic, fromData)
}

export function tableColumns(section) {
  return mapArray(section.columns, 'table.columns', (column, path) => plain(column, path).text)
}

// The Go renderer precompiles every static array, so the absence of a
// precompiled one means the field was bound to a cell.
function collect(section, field, precompiled, fromStatic, fromData) {
  if (Array.isArray(precompiled)) return precompiled.map(fromStatic)
  return mapArray(section[field], `${section.type}.${field}`, fromData)
}

function trusted(owner, key) {
  const html = owner?.render?.[key]
  if (typeof html !== 'string') throw new Error(`missing render.${key}`)
  return { html }
}

function plain(value, path) {
  if (!isScalar(value)) throw new Error(`${path} must be text, number, or boolean`)
  return { text: String(value) }
}

function mapArray(value, path, fn) {
  if (!Array.isArray(value)) throw new Error(`${path} must resolve to an array`)
  return value.map((item, index) => fn(item, `${path}[${index}]`))
}

function isScalar(value) {
  return ['string', 'number', 'boolean'].includes(typeof value)
}

function isRecord(value) {
  return !!value && typeof value === 'object' && !Array.isArray(value)
}
