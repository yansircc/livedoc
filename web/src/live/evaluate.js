// The one evaluator. It computes the static defaults at render time and the
// updates in the reader's browser, so the two can never disagree.
//
// Program: { inputs: [...], defs: { name: { params?, body } }, bindings: [node] }

export class LiveError extends Error {}

export const BUILTINS = {
  min: { arity: [1, Infinity], run: (...xs) => Math.min(...xs) },
  max: { arity: [1, Infinity], run: (...xs) => Math.max(...xs) },
  abs: { arity: [1, 1], run: Math.abs },
  round: { arity: [1, 2], run: (x, digits = 0) => Number(roundDecimal(x, wholeDigits(digits))) },
  floor: { arity: [1, 1], run: x => Math.floor(snap(x)) },
  ceil: { arity: [1, 1], run: x => Math.ceil(snap(x)) },
  sqrt: { arity: [1, 1], run: Math.sqrt },
  mod: { arity: [2, 2], run: remainder },
  exp: { arity: [1, 1], run: Math.exp },
  ln: { arity: [1, 1], run: Math.log },
}

const ARITHMETIC = {
  '+': (a, b) => cancel(a + b, a, b),
  '-': (a, b) => cancel(a - b, a, b),
  '*': (a, b) => a * b,
  '/': (a, b) => a / b,
  '^': (a, b) => a ** b,
}

export const COMPARISON = {
  '==': equal,
  '!=': (a, b) => !equal(a, b),
  '<': (a, b) => a < b && !equal(a, b),
  '<=': (a, b) => a < b || equal(a, b),
  '>': (a, b) => a > b && !equal(a, b),
  '>=': (a, b) => a > b || equal(a, b),
}

// evaluator binds a program to input values. Derived values are computed at
// most once. An input without a value leaves whatever depends on it without
// one too, and nothing else.
export function evaluator(program, values) {
  const memo = new Map(Object.entries(values))
  const run = (node, locals) => {
    switch (node.kind) {
      case 'value':
        return node.value
      case 'name': {
        if (locals && Object.hasOwn(locals, node.name)) return locals[node.name]
        if (!memo.has(node.name)) {
          if (!Object.hasOwn(program.defs, node.name)) throw new LiveError(`"${node.name}" has no value`)
          memo.set(node.name, run(program.defs[node.name].body, null))
        }
        return memo.get(node.name)
      }
      case 'call': {
        const args = node.args.map(arg => run(arg, locals))
        if (Object.hasOwn(BUILTINS, node.name)) return finite(BUILTINS[node.name].run(...args), node.name)
        const { params, body } = program.defs[node.name]
        return run(body, Object.fromEntries(params.map((param, i) => [param, args[i]])))
      }
      case 'negate':
        return -run(node.of, locals)
      case 'not':
        return !run(node.of, locals)
      case 'if':
        return run(run(node.test, locals) ? node.then : node.else, locals)
      case 'text':
        return node.parts.map(part => typeof part === 'string' ? part : display(run(part.of, locals), part.format)).join('')
      default: {
        if (node.kind === 'and') return run(node.left, locals) && run(node.right, locals)
        if (node.kind === 'or') return run(node.left, locals) || run(node.right, locals)
        const left = run(node.left, locals)
        const right = run(node.right, locals)
        if (node.kind in COMPARISON) return COMPARISON[node.kind](left, right)
        if (node.kind === '/' && right === 0) throw new LiveError('division by zero')
        return finite(ARITHMETIC[node.kind](left, right), node.kind)
      }
    }
  }
  return run
}

function finite(value, operation) {
  if (Number.isFinite(value)) return value
  throw new LiveError(`"${operation}" has no finite result here`)
}

// ─── numbers ────────────────────────────────────────────────────────────

// Binary fractions are an implementation detail: 0.1 + 0.2 equals 0.3, and a
// difference that is only rounding noise is zero.
function equal(a, b) {
  if (typeof a !== 'number') return a === b
  return a === b || Math.abs(a - b) <= 1e-9 * Math.max(Math.abs(a), Math.abs(b))
}

function cancel(result, a, b) {
  return Math.abs(result) < 1e-15 * Math.max(Math.abs(a), Math.abs(b)) ? 0 : result
}

// Takes the sign of the divisor, as in a spreadsheet.
function remainder(x, y) {
  const whole = y * Math.floor(snap(x / y))
  return cancel(x - whole, x, whole)
}

function snap(value) {
  return Number(value.toPrecision(14))
}

function wholeDigits(digits) {
  if (Number.isInteger(digits) && digits >= 0 && digits <= 10) return digits
  throw new LiveError('round keeps 0 to 10 decimals')
}

// Rounds the decimal number a reader sees, half away from zero.
function roundDecimal(value, digits) {
  const [mantissa, exponent] = Math.abs(value).toExponential(14).split('e')
  const scaled = Math.round(Number(`${mantissa}e${Number(exponent) + digits}`))
  if (scaled >= 1e21) return value.toFixed(0)
  const text = String(scaled).padStart(digits + 1, '0')
  const sign = value < 0 && scaled !== 0 ? '-' : ''
  return sign + (digits ? `${text.slice(0, -digits)}.${text.slice(-digits)}` : text)
}

export const FORMAT = /^(?=.),?(0(\.0+)?)?%?$/

export function display(value, format = '') {
  if (typeof value !== 'number') return value
  const percent = format.endsWith('%')
  const pattern = format.match(FORMAT)
  const scaled = percent ? shift(value, 2) : value
  let text = pattern?.[1]
    ? roundDecimal(scaled, pattern[2] ? pattern[2].length - 1 : 0)
    : String(Number(scaled.toPrecision(12)))
  if (format.startsWith(',') && !text.includes('e')) {
    const [whole, fraction] = text.split('.')
    text = whole.replace(/\B(?=(\d{3})+$)/g, ',') + (fraction ? `.${fraction}` : '')
  }
  return percent ? `${text}%` : text
}

// Moves the decimal point without binary drift: 0.035 ↔ 3.5.
export function shift(value, digits) {
  const [mantissa, exponent] = value.toExponential().split('e')
  return Number(`${mantissa}e${Number(exponent) + digits}`)
}

// ─── inputs ─────────────────────────────────────────────────────────────

// inDomain is the definition of an acceptable input value.
export function inDomain(input, value) {
  if (typeof value !== typeof input.value) return false
  if (typeof value === 'number' && !Number.isFinite(value)) return false
  if (input.options) return input.options.some(option => equal(option, value))
  if (input.min !== undefined && COMPARISON['<'](value, input.min)) return false
  if (input.max !== undefined && COMPARISON['>'](value, input.max)) return false
  return true
}

export function describeDomain(input) {
  const show = value => display(value, input.percent ? '%' : '')
  if (input.options) return input.options.map(show).join(' | ')
  if (input.min === undefined && input.max === undefined) return ''
  return `${input.min === undefined ? '' : show(input.min)}..${input.max === undefined ? '' : show(input.max)}`
}
