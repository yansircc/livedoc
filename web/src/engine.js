// Render-time entry, run by the Go CLI without a browser.
import './polyfill.js'
import { compile } from './live/compile.js'
import { DiagramError, renderMermaid } from './diagram/mermaid.js'

globalThis.livedocCompile = input => JSON.stringify(compile(JSON.parse(input)))

globalThis.livedocDiagram = source => {
  try {
    return JSON.stringify({ html: renderMermaid(source) })
  } catch (error) {
    if (error instanceof DiagramError) return JSON.stringify({ line: error.line, error: error.message })
    throw error
  }
}
