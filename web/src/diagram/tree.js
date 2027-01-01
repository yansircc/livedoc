import {
  measureNodeLabel,
  nextSvgID,
} from './primitives.js'
import {
  arrowMarkerScene,
  centeredTextScene,
  nodeShapeScene,
  polylineEdgeScene,
  renderSvgScene,
  sceneEl,
  svgScene,
} from './scene.js'

export function renderTreeSvg(s) {
  return renderSvgScene(treeToScene(layoutTree(s)))
}

const GAP = 20
const LEVEL_GAP = 64
const MARGIN = 16

// Children stand below each other in source order, beside their parent.
export function layoutTree(s) {
  const nodes = []
  const edges = []
  const columns = []

  const measure = (raw, depth) => {
    const children = raw.children.map(child => measure(child, depth + 1))
    const node = { label: raw.label, depth, hasChildren: children.length > 0 }
    const size = measureTreeNode(node)
    columns[depth] = Math.max(columns[depth] || 0, size.width)
    const stack = children.reduce((sum, child) => sum + child.extent, GAP * Math.max(0, children.length - 1))
    return { node, size, children, stack, extent: Math.max(size.height, stack) }
  }
  const root = measure(s.root, 0)
  const lefts = columns.map((_, depth) => MARGIN + columns.slice(0, depth).reduce((sum, width) => sum + width + LEVEL_GAP, 0))

  const place = ({ node, size, children, stack, extent }, top) => {
    const point = { x: lefts[node.depth] + size.width / 2, y: top + extent / 2 }
    nodes.push({ node, size, point })
    let next = top + (extent - stack) / 2
    for (const child of children) {
      const target = place(child, next)
      const bend = lefts[child.node.depth] - LEVEL_GAP / 2
      edges.push({ points: [
        { x: point.x + size.width / 2, y: point.y },
        { x: bend, y: point.y },
        { x: bend, y: target.y },
        { x: target.x - child.size.width / 2, y: target.y },
      ] })
      next += child.extent + GAP
    }
    return point
  }
  place(root, MARGIN)

  return {
    width: Math.ceil(lefts[lefts.length - 1] + columns[columns.length - 1] + MARGIN),
    height: Math.ceil(root.extent + 2 * MARGIN),
    markerID: nextSvgID('tree-svg-arrow'),
    nodes,
    edges,
  }
}

export function treeToScene(layout) {
  return svgScene({
    class: 'tree-svg',
    width: layout.width,
    height: layout.height,
    viewBox: `0 0 ${layout.width} ${layout.height}`,
    role: 'graphics-document document',
    'aria-roledescription': 'tree',
  }, [
    arrowMarkerScene(layout.markerID),
    sceneEl('g', { class: 'tree-svg-edges' }, layout.edges.map(edge => treeEdgeScene(edge, layout.markerID))),
    sceneEl('g', { class: 'tree-svg-nodes' }, layout.nodes.map(node => treeNodeScene(node))),
  ])
}

function treeNodeScene({ node, point, size }) {
  const role = node.depth === 0 ? 'root' : node.hasChildren ? 'branch' : 'leaf'
  return sceneEl('g', {
    class: `node tree-svg-node ${role} depth-${node.depth}`,
    transform: `translate(${point.x}, ${point.y})`,
  }, [
    nodeShapeScene(size.shape, size),
    centeredTextScene(size.lines, { className: 'tree-svg-label', textColor: size.textColor }),
  ])
}

function treeEdgeScene(edge, markerID) {
  return polylineEdgeScene(edge, {
    markerID,
    groupClass: 'edgePath tree-svg-edge solid',
    pathClass: 'path tree-svg-link solid',
    labelGroupClass: 'edgeLabel tree-svg-edge-label',
    labelTextClass: 'tree-svg-edge-text',
  })
}

function measureTreeNode(node) {
  const shape = node.depth === 0 || node.hasChildren ? 'round' : 'rect'
  const size = measureNodeLabel(node.label, {
    shape,
    maxWeight: node.depth === 0 ? 20 : 16,
    paddingX: node.depth === 0 ? 46 : 36,
    paddingY: 26,
    minWidth: node.depth === 0 ? 132 : 108,
    minHeight: 50,
  })
  return { ...size, shape }
}
