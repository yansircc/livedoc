// Browser entry. The document is complete without it; this adds what only a
// reader's action can need.
import { evaluator, inDomain } from './live/evaluate.js'
import { fromControl, toControl } from './live/controls.js'

const slot = id => {
  const node = document.getElementById(id)
  return node && JSON.parse(node.textContent)
}

installLive(slot('livedoc-program'))
installSource()
installReveal()

function installLive(program) {
  if (!program) return
  const values = Object.fromEntries(program.inputs.map(input => [input.name, input.value]))
  const outputs = [...document.querySelectorAll('[data-live]')]
  const titled = document.querySelector('[data-title] [data-live]')?.closest('[data-title]')

  const update = () => {
    const run = evaluator(program, values)
    const texts = program.bindings.map(binding => {
      try {
        return run(binding, null)
      } catch {
        return '—' // no result for these inputs: never leave an old one standing
      }
    })
    for (const output of outputs) {
      const text = texts[output.dataset.live]
      if (output.textContent !== text) output.textContent = text
    }
    if (titled) document.title = titled.textContent
  }

  const read = (control, input) => {
    if (control.type === 'checkbox') return control.checked
    if (control.tagName === 'SELECT') return input.options[control.value]
    return fromControl(input, control.value)
  }

  document.addEventListener('input', event => {
    const control = event.target.closest('[data-input]')
    if (!control) return
    const input = program.inputs[control.dataset.input]
    const value = read(control, input)
    const valid = inDomain(input, value)
    const peers = document.querySelectorAll(`[data-input="${control.dataset.input}"]`)
    const hint = control.closest('.live-input').querySelector('.live-hint')
    if (hint) hint.textContent = valid ? '' : invalidText(hint.dataset.range)
    for (const peer of peers) {
      peer.toggleAttribute('aria-invalid', false)
      if (valid && peer !== control && peer.type !== 'checkbox') peer.value = toControl(input, value)
    }
    if (valid) values[input.name] = value
    else {
      delete values[input.name]
      control.setAttribute('aria-invalid', 'true')
    }
    update()
  })
  for (const panel of document.querySelectorAll('.live-inputs')) panel.disabled = false
}

function invalidText(range) {
  if (document.documentElement.lang.startsWith('zh')) return `请输入${range ? ` ${range} 之间的` : ''}数字；相关结果暂不显示`
  return `Enter a number${range ? ` within ${range}` : ''}; results that depend on it are hidden`
}

// The source is shown in this page: some mobile viewers guess the encoding of
// a standalone file and garble Chinese. The download holds the same bytes.
function installSource() {
  const open = document.querySelector('.source-open')
  const dialog = document.querySelector('.source-preview')
  const link = dialog.querySelector('a')
  open.hidden = false
  open.addEventListener('click', () => {
    if (!link.hasAttribute('href')) {
      const source = slot('livedoc-source')
      dialog.querySelector('pre').textContent = source
      link.href = URL.createObjectURL(new Blob([source], { type: 'text/markdown;charset=utf-8' }))
    }
    dialog.showModal()
  })
  dialog.querySelector('button').addEventListener('click', () => dialog.close())
}

// A link into a closed fold or an inactive tab opens it. A tab group always
// shows one tab, so the open tab does not close.
function installReveal() {
  const reveal = hash => {
    let id
    try { id = decodeURIComponent(hash.slice(1)) } catch { return }
    const target = id && document.getElementById(id)
    if (!target) return
    for (let fold = target.closest('details'); fold; fold = fold.parentElement.closest('details')) fold.open = true
    target.scrollIntoView()
  }
  document.addEventListener('click', event => {
    const link = event.target.closest('a[href^="#"]')
    if (link) reveal(link.getAttribute('href'))
    const tab = event.target.closest('.tabs > details[open] > summary')
    if (tab) event.preventDefault()
  })
  addEventListener('hashchange', () => reveal(location.hash))
  reveal(location.hash)
}
