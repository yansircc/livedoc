// The form control of one input, as markup. Its value attributes are the
// defaults, so it reads correctly even where scripts never run.
import { escapeXML } from '../diagram/svg.js'
import { describeDomain, display, shift } from './evaluate.js'

// A control shows percentages as 3.5, next to a % sign.
export function toControl(input, value) {
  return typeof value === 'number' ? String(input.percent ? shift(value, 2) : value) : String(value)
}

export function fromControl(input, text) {
  if (typeof input.value !== 'number') return text
  if (!text.trim()) return NaN
  const value = Number(text)
  return input.percent && Number.isFinite(value) ? shift(value, -2) : value
}

export function controlHTML(input, index) {
  const attr = value => `"${escapeXML(value)}"`
  const label = `<span class="live-label">${escapeXML(input.label)}</span>`
  const key = `data-input="${index}"`
  if (typeof input.value === 'boolean') {
    return `<label class="live-input live-check"><input type="checkbox" ${key}${input.value ? ' checked' : ''}>${label}</label>`
  }
  if (input.options) {
    const options = input.options.map((option, i) =>
      `<option value="${i}"${option === input.value ? ' selected' : ''}>${escapeXML(display(option, input.percent ? '%' : ''))}</option>`)
    return `<label class="live-input">${label}<select ${key}>${options.join('')}</select></label>`
  }
  const value = `value=${attr(toControl(input, input.value))}`
  if (typeof input.value === 'string') {
    return `<label class="live-input">${label}<input type="text" ${key} ${value}></label>`
  }
  const bound = (name, limit) => limit === undefined ? '' : ` ${name}=${attr(toControl(input, limit))}`
  const limits = bound('min', input.min) + bound('max', input.max)
  const number = `<input type="number" inputmode="decimal" ${key} ${value}${limits} step=${attr(input.step ? toControl(input, input.step) : 'any')}>`
  const slider = input.step && input.min !== undefined && input.max !== undefined
    ? `<input type="range" ${key} ${value}${limits} step=${attr(toControl(input, input.step))} aria-label=${attr(input.label)}>` : ''
  const range = describeDomain(input)
  return `<div class="live-input"><label>${label}<span class="live-number">${number}${input.percent ? '<span>%</span>' : ''}</span></label>${slider}`
    + `<span class="live-hint" role="status"${range ? ` data-range=${attr(range)}` : ''}></span></div>`
}
