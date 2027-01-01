// Reads the Mermaid subset the SVG backends can draw faithfully. Anything else
// is an error on its own line: a diagram never silently loses a statement.
import { renderERSvg } from './er.js'
import { renderFlowSvg } from './flow.js'
import { renderQuadrantSvg } from './quadrant.js'
import { renderSequenceSvg } from './sequence.js'
import { renderStateSvg } from './state.js'
import { renderTreeSvg } from './tree.js'
import { WORD } from '../names.js'

const ID = `${WORD}(?:-${WORD})*`
const re = source => new RegExp(source)

const KINDS = [
  { header: /^(?:flowchart|graph)(?:\s+(TB|TD|BT|LR|RL))?$/, name: 'flow', parse: parseFlow, render: renderFlowSvg },
  { header: /^sequenceDiagram$/, name: 'sequence', parse: parseSequence, render: renderSequenceSvg },
  { header: /^stateDiagram(?:-v2)?$/, name: 'state', parse: parseState, render: renderStateSvg },
  { header: /^erDiagram$/, name: 'er', parse: parseER, render: renderERSvg },
  { header: /^mindmap$/, name: 'tree', parse: parseMindmap, render: renderTreeSvg },
  { header: /^quadrantChart$/, name: 'quadrant', parse: parseQuadrant, render: renderQuadrantSvg },
]

export class DiagramError extends Error {
  constructor(line, message) {
    super(message)
    this.line = line
  }
}

// renderMermaid returns markup; line numbers in errors are 0-based offsets
// into the source.
export function renderMermaid(source) {
  const lines = source.split('\n')
    .map((text, line) => ({ line, indent: text.match(/^\s*/)[0].length, text: text.replace(/^\s*%%.*$/, '').trim() }))
    .filter(item => item.text)
  if (lines.length === 0) throw new DiagramError(0, 'empty diagram')
  const [head, ...body] = lines
  for (const kind of KINDS) {
    const match = head.text.replace(/;$/, '').match(kind.header)
    if (!match) continue
    const model = kind.parse(body, match)
    let svg
    try {
      svg = kind.render(model)
    } catch (error) {
      throw new DiagramError(head.line, error.message)
    }
    svg.setAttribute('style', `--natural-width:${svg.attrs.get('width')}px`)
    return `<div class="diagram-block diagram-${kind.name}" tabindex="0">${svg}</div>`
  }
  throw new DiagramError(head.line, `unsupported diagram "${head.text}"; use flowchart, sequenceDiagram, stateDiagram-v2, erDiagram, mindmap, or quadrantChart`)
}

function unsupported(item, kind) {
  return new DiagramError(item.line, `unsupported ${kind} statement: ${item.text}`)
}

function label(raw) {
  const text = raw.trim()
  const quoted = text.match(/^"([^"]*)"$/)
  return (quoted ? quoted[1] : text).replace(/<br\s*\/?>/g, '\n').replace(/#quot;/g, '"')
}

// ─── flowchart ──────────────────────────────────────────────────────────

const SHAPES = [
  ['([', '])', 'stadium'],
  ['((', '))', 'circle'],
  ['[', ']', 'rect'],
  ['(', ')', 'round'],
  ['{', '}', 'diamond'],
]
const LINKS = [
  { open: /^--(?!-|>)\s*(.+?)\s*--+>/, style: 'solid', arrow: true },
  { open: /^--(?!-|>)\s*(.+?)\s*---+/, style: 'solid', arrow: false },
  { open: /^-\.(?!-)\s*(.+?)\s*\.+->/, style: 'dotted', arrow: true },
  { open: /^==(?!=|>)\s*(.+?)\s*==+>/, style: 'thick', arrow: true },
  { open: /^--+>/, style: 'solid', arrow: true },
  { open: /^---+/, style: 'solid', arrow: false },
  { open: /^-\.+->/, style: 'dotted', arrow: true },
  { open: /^-\.+-/, style: 'dotted', arrow: false },
  { open: /^==+>/, style: 'thick', arrow: true },
]

function parseFlow(lines, [, direction]) {
  const nodes = new Map()
  const edges = []
  for (const item of lines) {
    if (/^(subgraph|end|classDef|class|style|linkStyle|click|direction)\b/.test(item.text)) throw unsupported(item, 'flowchart')
    let rest = item.text
    const fail = () => new DiagramError(item.line, `cannot read flowchart at "${rest}"`)
    const skip = () => { rest = rest.trimStart() }

    const node = () => {
      const match = rest.match(re(`^${ID}`))
      if (!match) throw fail()
      const id = match[0]
      rest = rest.slice(id.length)
      for (const [open, close, shape] of SHAPES) {
        if (!rest.startsWith(open)) continue
        const body = rest.slice(open.length)
        const quoted = body.match(/^\s*"[^"]*"\s*/)
        const end = body.indexOf(close, quoted ? quoted[0].length : 0)
        if (end < 0 || (quoted && end !== quoted[0].length)) throw fail()
        const text = body.slice(0, end)
        if (!quoted && /[[\](){}]/.test(text)) {
          throw new DiagramError(item.line, `quote the label of "${id}": ${open}"${text}"${close}`)
        }
        nodes.set(id, { id, label: label(text), shape })
        rest = body.slice(end + close.length)
        return id
      }
      if (!nodes.has(id)) nodes.set(id, { id, label: id, shape: 'rect' })
      return id
    }
    const group = () => {
      const ids = [node()]
      for (skip(); rest.startsWith('&'); skip()) {
        rest = rest.slice(1)
        skip()
        ids.push(node())
      }
      return ids
    }
    const link = () => {
      for (const { open, style, arrow } of LINKS) {
        const match = rest.match(open)
        if (!match) continue
        rest = rest.slice(match[0].length)
        skip()
        let text = match[1] || ''
        const piped = rest.match(/^\|([^|]*)\|/)
        if (piped) {
          text = piped[1]
          rest = rest.slice(piped[0].length)
          skip()
        }
        return { style, arrow, label: label(text) }
      }
      throw fail()
    }

    let from = group()
    while (rest && rest[0] !== ';') {
      const edge = link()
      const to = group()
      for (const a of from) for (const b of to) edges.push({ from: a, to: b, ...edge })
      from = to
    }
    if (rest.replace(/^;\s*/, '')) throw new DiagramError(item.line, 'write one flowchart statement per line')
  }
  return { direction: direction === 'TD' ? 'TB' : direction || 'TB', nodes: [...nodes.values()], edges }
}

// ─── sequence ───────────────────────────────────────────────────────────

function parseSequence(lines) {
  const actors = new Map()
  const messages = []
  const use = id => { if (!actors.has(id)) actors.set(id, { id, label: id }) }
  for (const item of lines) {
    const declared = item.text.match(/^(?:participant|actor)\s+(\S+)(?:\s+as\s+(.+))?$/)
    if (declared) {
      actors.set(declared[1], { id: declared[1], label: label(declared[2] || declared[1]) })
      continue
    }
    const message = item.text.match(re(String.raw`^(${ID})\s*(-->>|->>|--\)|-\))\s*(${ID})\s*:\s*(.+)$`))
    if (!message) throw unsupported(item, 'sequence')
    use(message[1])
    use(message[3])
    messages.push({ from: message[1], to: message[3], style: message[2].startsWith('--') ? 'dashed' : 'solid', text: label(message[4]) })
  }
  return { actors: [...actors.values()], messages }
}

// ─── state ──────────────────────────────────────────────────────────────

function parseState(lines) {
  const states = new Map()
  const model = { transitions: [], final: [] }
  const use = id => { if (!states.has(id)) states.set(id, { id, label: id }) }
  for (const item of lines) {
    const direction = item.text.match(/^direction\s+(TB|BT|LR|RL)$/)
    if (direction) { model.direction = direction[1]; continue }
    const named = item.text.match(re(`^state\\s+"([^"]+)"\\s+as\\s+(${ID})$`))
    if (named) { states.set(named[2], { id: named[2], label: named[1] }); continue }
    const edge = item.text.match(re(String.raw`^(\[\*\]|${ID})\s*-->\s*(\[\*\]|${ID})(?:\s*:\s*(.+))?$`))
    if (edge) {
      const [, from, to, text = ''] = edge
      if (from !== '[*]') use(from)
      if (to !== '[*]') use(to)
      if (from === '[*]' && to === '[*]') throw unsupported(item, 'state')
      if (from === '[*]') {
        if (model.initial) throw new DiagramError(item.line, 'a state diagram has one start')
        model.initial = { id: to, label: label(text) }
      } else if (to === '[*]') model.final.push({ id: from, label: label(text) })
      else model.transitions.push({ from, to, label: label(text) })
      continue
    }
    const described = item.text.match(re(`^(${ID})\\s*:\\s*(.+)$`))
    if (!described) throw unsupported(item, 'state')
    states.set(described[1], { id: described[1], label: label(described[2]) })
  }
  return { ...model, states: [...states.values()] }
}

// ─── entity relationship ────────────────────────────────────────────────

const LEFT = { '|o': 'zero_or_one', '||': 'one', '}o': 'zero_or_more', '}|': 'one_or_more' }
const RIGHT = { 'o|': 'zero_or_one', '||': 'one', 'o{': 'zero_or_more', '|{': 'one_or_more' }

function parseER(lines) {
  const entities = new Map()
  const relationships = []
  const use = id => {
    if (!entities.has(id)) entities.set(id, { id, label: id, attributes: [] })
    return entities.get(id)
  }
  let open = null
  for (const item of lines) {
    if (open) {
      if (item.text === '}') { open = null; continue }
      const attribute = item.text.match(re(String.raw`^(\S+)\s+(${ID})(?:\s+((?:PK|FK|UK)(?:\s*,\s*(?:PK|FK|UK))*))?$`))
      if (!attribute) throw unsupported(item, 'entity attribute')
      open.attributes.push({ type: attribute[1], name: attribute[2], key: attribute[3] || '' })
      continue
    }
    const entity = item.text.match(re(String.raw`^(${ID})(?:\["?([^"\]]+)"?\])?\s*(\{)?$`))
    if (entity) {
      const target = use(entity[1])
      if (entity[2]) target.label = entity[2]
      if (entity[3]) open = target
      continue
    }
    const link = item.text.match(re(String.raw`^(${ID})\s+(\|o|\|\||\}o|\}\|)(--|\.\.)(o\||\|\||o\{|\|\{)\s+(${ID})\s*:\s*(.+)$`))
    if (!link) throw unsupported(item, 'entity relationship')
    use(link[1])
    use(link[5])
    relationships.push({
      from: link[1],
      to: link[5],
      fromCardinality: LEFT[link[2]],
      toCardinality: RIGHT[link[4]],
      style: link[3] === '..' ? 'dotted' : 'solid',
      label: label(link[6]),
    })
  }
  if (open) throw new DiagramError(lines[lines.length - 1].line, `entity ${open.id} is missing its closing }`)
  return { entities: [...entities.values()], relationships }
}

// ─── mindmap ────────────────────────────────────────────────────────────

function parseMindmap(lines) {
  let root = null
  const stack = []
  for (const item of lines) {
    if (item.text.startsWith(':::') || item.text.startsWith('::icon')) throw unsupported(item, 'mindmap')
    const shaped = item.text.match(re(`^(?:${ID})?(?:\\(\\((.+)\\)\\)|\\[(.+)\\]|\\((.+)\\))$`))
    const text = shaped ? shaped[1] || shaped[2] || shaped[3] : item.text
    const node = { label: label(text), children: [] }
    while (stack.length && stack[stack.length - 1].indent >= item.indent) stack.pop()
    if (stack.length) stack[stack.length - 1].node.children.push(node)
    else if (root) throw new DiagramError(item.line, 'a mindmap has one root; indent this line under it')
    else root = node
    stack.push({ indent: item.indent, node })
  }
  return { root }
}

// ─── quadrant ───────────────────────────────────────────────────────────

function parseQuadrant(lines) {
  const model = { axes: {}, quadrants: {}, items: [] }
  for (const item of lines) {
    const title = item.text.match(/^title\s+(.+)$/)
    if (title) { model.title = title[1]; continue }
    const axis = item.text.match(/^([xy])-axis\s+(.+?)(?:\s*-->\s*(.+))?$/)
    if (axis) {
      model.axes[axis[1]] = axis[3] ? { low: label(axis[2]), high: label(axis[3]) } : { label: label(axis[2]) }
      continue
    }
    const quadrant = item.text.match(/^quadrant-([1-4])\s+(.+)$/)
    if (quadrant) { model.quadrants[`q${quadrant[1]}`] = label(quadrant[2]); continue }
    const point = item.text.match(/^(.+?)\s*:\s*\[\s*([\d.]+)\s*,\s*([\d.]+)\s*\]$/)
    if (!point) throw unsupported(item, 'quadrant')
    const [x, y] = [Number(point[2]), Number(point[3])]
    if (!(x >= 0 && x <= 1 && y >= 0 && y <= 1)) throw new DiagramError(item.line, 'quadrant points lie between 0 and 1')
    model.items.push({ label: label(point[1]), x, y })
  }
  return model
}
