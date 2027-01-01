import {
  measureLine,
  nextSvgID,
  wrapLabel,
} from './primitives.js'
import {
  arrowMarkerScene,
  renderSvgScene,
  sceneEl,
  sceneText,
  sceneTextNode,
  svgScene,
} from './scene.js'

export function renderSequenceSvg(s) {
  return renderSvgScene(sequenceToScene(layoutSequence(s)))
}

export function layoutSequence(s) {
  const actors = s.actors || []
  if (actors.length === 0) throw new Error('sequence diagram requires actors')

  const actorSet = new Set(actors.map(actor => actor.id))
  for (const message of s.messages || []) {
    if (!actorSet.has(message.from) || !actorSet.has(message.to)) {
      throw new Error(`sequence message references undeclared actor: ${message.from} -> ${message.to}`)
    }
  }

  const actorWidths = actors.map(actor => Math.max(104, measureLine(actor.label, 7.4) + 42))
  const order = new Map(actors.map((actor, index) => [actor.id, index]))
  // A message label must fit between the two lifelines it connects.
  const labelLanes = (s.messages || []).map(message => {
    const span = Math.abs(order.get(message.from) - order.get(message.to)) || 1
    const widest = Math.max(...wrapLabel(message.text, 22).map(line => measureLine(line, 7)))
    return (widest + 24) / span
  })
  const lane = Math.ceil(Math.max(150, Math.max(...actorWidths) + 42, ...labelLanes))
  const left = Math.ceil(Math.max(72, Math.max(...actorWidths) / 2 + 8))
  const top = 28
  const actorHeight = 42
  const extraLines = Math.max(0, ...(s.messages || []).map(message => wrapLabel(message.text, 22).length - 1))
  const messageTop = 110 + extraLines * 16
  const rowHeight = 54 + extraLines * 16
  const bottom = 42
  const width = left * 2 + Math.max(0, actors.length - 1) * lane
  const height = messageTop + (s.messages || []).length * rowHeight + bottom
  const markerID = nextSvgID('sequence-svg-arrow')
  const xByActor = new Map(actors.map((actor, index) => [actor.id, left + index * lane]))

  return {
    width,
    height,
    markerID,
    top,
    actorHeight,
    actors: actors.map((actor, index) => ({
      label: actor.label,
      x: xByActor.get(actor.id),
      y: top,
      width: actorWidths[index],
      height: actorHeight,
    })),
    lifelines: actors.map(actor => ({
      x: xByActor.get(actor.id),
      y1: top + actorHeight,
      y2: height - 20,
    })),
    messages: (s.messages || []).map((message, index) => ({
      ...message,
      fromX: xByActor.get(message.from),
      toX: xByActor.get(message.to),
      y: messageTop + index * rowHeight,
    })),
  }
}

export function sequenceToScene(layout) {
  return svgScene({
    class: 'sequence-svg',
    width: layout.width,
    height: layout.height,
    viewBox: `0 0 ${layout.width} ${layout.height}`,
    role: 'graphics-document document',
    'aria-roledescription': 'sequence diagram',
  }, [
    arrowMarkerScene(layout.markerID),
    sceneEl('g', { class: 'sequence-svg-lifelines' }, layout.lifelines.map(line => sceneEl('line', {
      class: 'sequence-svg-lifeline',
      x1: line.x,
      y1: line.y1,
      x2: line.x,
      y2: line.y2,
    }))),
    sceneEl('g', { class: 'sequence-svg-messages' }, layout.messages.map(message => messageScene(message, layout.markerID))),
    sceneEl('g', { class: 'sequence-svg-actors' }, layout.actors.map(actor => actorScene(actor))),
  ])
}

function actorScene(actor) {
  return sceneEl('g', {
    class: 'sequence-svg-actor',
    transform: `translate(${actor.x}, ${actor.y})`,
  }, [
    sceneEl('rect', {
    x: -actor.width / 2,
    y: 0,
    width: actor.width,
    height: actor.height,
    rx: 8,
    ry: 8,
    }),
    sceneText('text', {
    class: 'sequence-svg-actor-label',
    x: 0,
    y: actor.height / 2,
    'text-anchor': 'middle',
    'dominant-baseline': 'middle',
    }, actor.label),
  ])
}

function messageScene(message, markerID) {
  const fromX = message.fromX
  const toX = message.toX
  const y = message.y
  const dashed = message.style === 'dashed'
  if (fromX === toX) {
    const loopWidth = 54
    const loopHeight = 26
    return sceneEl('g', { class: `sequence-svg-message ${dashed ? 'dashed' : 'solid'}` }, [
      sceneEl('path', {
      class: 'path sequence-svg-message-line self',
      d: `M ${fromX} ${y} L ${fromX + loopWidth} ${y} L ${fromX + loopWidth} ${y + loopHeight} L ${fromX} ${y + loopHeight}`,
      fill: 'none',
      'marker-end': `url(#${markerID})`,
      }),
      labelScene(message.text, fromX + loopWidth / 2, y - 12),
    ])
  }

  return sceneEl('g', { class: `sequence-svg-message ${dashed ? 'dashed' : 'solid'}` }, [
    sceneEl('path', {
    class: 'path sequence-svg-message-line',
    d: `M ${fromX} ${y} L ${toX} ${y}`,
    fill: 'none',
    'marker-end': `url(#${markerID})`,
    }),
    labelScene(message.text, (fromX + toX) / 2, y - 12),
  ])
}

function labelScene(text, x, y) {
  const lines = wrapLabel(String(text || ''), 22)
  const startY = -(lines.length - 1) * 16 // the last line sits just above the arrow
  return sceneEl('g', {
    class: 'edgeLabel sequence-svg-message-label',
    transform: `translate(${x}, ${y})`,
  }, [
    sceneEl('text', {
    class: 'sequence-svg-message-text',
    'text-anchor': 'middle',
    'dominant-baseline': 'middle',
    }, lines.map((line, index) => sceneEl('tspan', { x: 0, y: startY + index * 16 }, [sceneTextNode(line)]))),
  ])
}
