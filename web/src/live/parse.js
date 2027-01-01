// Parses `live` blocks and {{ }} bindings. Line numbers are document lines.
import { NAME as NAME_PATTERN } from '../names.js'
import { BUILTINS, FORMAT } from './evaluate.js'

export class SourceError extends Error {
  constructor(line, message) {
    super(message)
    this.line = line
  }
}

const NAME = new RegExp(NAME_PATTERN, 'y')
const NUMBER = /\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/y
const SPACE = /(?:\s|#[^\n]*)+/y
const SYMBOL = /==|!=|<=|>=|\.\.|\}\}|[-+*/^<>=(),|:]/y
const RESERVED = new Set(['input', 'test', 'in', 'step', 'with', 'if', 'then', 'else', 'and', 'or', 'not', 'true', 'false'])
const MAX_DEPTH = 100

// Punctuation an input method may leave behind, with what was meant.
const FULL_WIDTH = { '（': '(', '）': ')', '，': ',', '：': ':', '“': '"', '”': '"', '＝': '=', '＞': '>', '＜': '<', '｜': '|', '％': '%', '；': 'a new line' }

// parseBlock reads the statements of one block: a statement starts at the
// block's left edge and continues over the indented lines below it.
export function parseBlock(lines) {
  const statements = []
  for (const { line, text } of lines) {
    if (!text.trim() || /^\s*#/.test(text)) {
      if (statements.length) statements[statements.length - 1].text += '\n'
      continue
    }
    if (/^\s/.test(text) && statements.length) statements[statements.length - 1].text += '\n' + text
    else statements.push({ line, text })
    statements[statements.length - 1].end = line
  }
  const parsed = []
  const errors = []
  for (const { line, text } of statements) {
    try {
      parsed.push(new Parser(text, line).statement())
    } catch (error) {
      if (!(error instanceof SourceError)) throw error
      errors.push(error)
    }
  }
  return { statements: parsed, errors }
}

// parseBinding reads what stands between {{ and }}.
export function parseBinding(text, line) {
  const parser = new Parser(text + '}}', line)
  const binding = parser.interpolation()
  if (parser.position !== parser.text.length) throw parser.error('unexpected text after }}')
  return binding
}

class Parser {
  constructor(text, line) {
    this.text = text
    this.start = line
    this.position = 0
    this.depth = 0
  }

  get line() {
    return this.start + (this.text.slice(0, this.position).match(/\n/g) || []).length
  }

  error(message) {
    return new SourceError(this.line, message)
  }

  // ─── scanning ─────────────────────────────────────────────────────────

  match(pattern) {
    pattern.lastIndex = this.position
    const found = pattern.exec(this.text)
    return found ? found[0] : ''
  }

  skip() {
    this.position += this.match(SPACE).length
  }

  peek(pattern) {
    this.skip()
    return this.match(pattern)
  }

  take(symbol) {
    if (this.peek(SYMBOL) !== symbol) return false
    this.position += symbol.length
    return true
  }

  word(word) {
    if (this.peek(NAME) !== word) return false
    this.position += word.length
    return true
  }

  expect(symbol, where) {
    if (!this.take(symbol)) throw this.unexpected(`expected "${symbol}" ${where}`)
  }

  unexpected(wanted) {
    this.skip()
    const rest = this.text.slice(this.position)
    const hint = FULL_WIDTH[rest[0]]
    if (hint) return this.error(`${wanted}, found full-width "${rest[0]}"; write ${hint}`)
    if (!rest || rest === '}}') return this.error(`${wanted}, but the line ends`)
    const found = this.match(NAME) || this.match(NUMBER) || this.match(SYMBOL) || rest[0]
    return this.error(`${wanted}, found "${found}"`)
  }

  newName(what) {
    const name = this.peek(NAME)
    if (!name) throw this.unexpected(`expected a name for the ${what}`)
    if (RESERVED.has(name)) throw this.error(`"${name}" is a keyword; choose another name`)
    if (Object.hasOwn(BUILTINS, name)) throw this.error(`"${name}" is a built-in function; choose another name`)
    this.position += name.length
    return name
  }

  end() {
    this.skip()
    if (this.position < this.text.length) throw this.unexpected('expected the end of the statement')
  }

  // ─── statements ───────────────────────────────────────────────────────

  statement() {
    const line = this.line
    let statement
    if (this.word('input')) statement = this.input()
    else if (this.word('test')) statement = this.test()
    else statement = this.definition()
    this.end()
    return { line, ...statement }
  }

  input() {
    const name = this.newName('input')
    const label = this.peek(/"/y) ? this.plainText() : name
    this.expect('=', `and a default value after "input ${name}"`)
    const input = { type: 'input', name, label, ...this.literal() }
    const kind = typeof input.value
    if (this.word('in')) {
      if (kind === 'boolean') throw this.error('true/false inputs take no "in"')
      const first = this.peek(SYMBOL) === '..' ? null : this.literal()
      if (kind === 'number' && this.take('..')) {
        if (first) input.min = first.value
        const last = this.peek(NUMBER) || this.peek(/-/y) ? this.literal() : null
        if (last) input.max = last.value
        if (!first && !last) throw this.error('a range needs at least one end, as in 0..')
        if (first && last && !(first.value < last.value)) throw this.error('a range runs from low to high')
      } else {
        if (!first) throw this.unexpected('expected the choices')
        input.options = [first.value]
        while (this.take('|')) input.options.push(this.literal().value)
        if (input.options.length < 2) throw this.unexpected(kind === 'number' ? 'expected ".." or "|"' : 'expected "|" and another choice')
        if (new Set(input.options).size < input.options.length) throw this.error('the same choice is listed twice')
        if (input.options.some(option => typeof option !== kind)) throw this.error('choices and default must be of one type')
      }
    }
    if (this.word('step')) {
      if (kind !== 'number' || input.options) throw this.error('"step" only applies to a number range')
      input.step = this.literal().value
      if (!(input.step > 0)) throw this.error('"step" must be above 0')
    }
    return input
  }

  test() {
    const expression = this.expression()
    const given = []
    if (this.word('with')) {
      do {
        const name = this.peek(NAME)
        if (!name) throw this.unexpected('expected an input name')
        this.position += name.length
        this.expect('=', `after "${name}"`)
        given.push({ name, value: this.literal().value })
      } while (this.take(','))
    }
    return { type: 'test', expression, given }
  }

  definition() {
    const name = this.newName('value')
    let params
    if (this.take('(')) {
      params = []
      do params.push(this.newName('parameter')); while (this.take(','))
      if (new Set(params).size < params.length) throw this.error('parameter names repeat')
      this.expect(')', 'after the parameters')
    }
    this.expect('=', `after "${name}"`)
    return { type: 'define', name, params, body: this.expression() }
  }

  // ─── literals ─────────────────────────────────────────────────────────

  number() {
    const digits = this.peek(NUMBER)
    this.position += digits.length
    if (this.match(NAME)) throw this.error(`write a space or operator between ${digits} and "${this.match(NAME)}"`)
    if (!Number.isFinite(Number(digits))) throw this.error(`${digits} is too large`)
    if (this.text[this.position] !== '%') return { value: Number(digits) }
    this.position++
    return { value: Number(`${digits}e-2`) || Number(digits) / 100, percent: true }
  }

  literal() {
    const negative = this.take('-')
    if (this.peek(NUMBER)) {
      const number = this.number()
      return negative ? { ...number, value: -number.value } : number
    }
    if (!negative) {
      if (this.peek(/"/y)) return { value: this.plainText() }
      if (this.word('true')) return { value: true }
      if (this.word('false')) return { value: false }
    }
    throw this.unexpected('expected a plain value (number, "text", true, or false)')
  }

  plainText() {
    const { parts } = this.string()
    if (parts.some(part => typeof part !== 'string')) throw this.error('{{ }} cannot be used here')
    return parts.join('')
  }

  string() {
    const line = this.line
    this.position++
    const parts = []
    let plain = ''
    for (;;) {
      const char = this.text[this.position]
      if (char === undefined || char === '\n') throw this.error('text is missing its closing "')
      if (char === '"') break
      if (char === '\\') {
        const next = this.text[this.position + 1]
        if (!next || !'"\\{'.includes(next)) throw this.error(String.raw`only \" \\ and \{ are escapes`)
        plain += next
        this.position += 2
      } else if (this.text.startsWith('{{', this.position)) {
        this.position += 2
        if (plain) parts.push(plain)
        plain = ''
        parts.push(this.interpolation())
      } else {
        plain += char
        this.position++
      }
    }
    this.position++
    if (plain || !parts.length) parts.push(plain)
    return { kind: 'text', line, parts }
  }

  interpolation() {
    const line = this.line
    const of = this.expression()
    let format = ''
    if (this.take(':')) {
      const end = this.text.indexOf('}}', this.position)
      format = this.text.slice(this.position, end < 0 ? undefined : end).trim()
      if (!FORMAT.test(format)) throw this.error(`unknown format "${format}"; use 0, 0.00, ",0", ",0.00", 0%, or 0.0%`)
      if (end >= 0) this.position = end
    }
    this.expect('}}', 'to close the binding')
    return { line, of, format }
  }

  // ─── expressions, loosest first ───────────────────────────────────────

  expression() {
    if (++this.depth > MAX_DEPTH) throw this.error('expression is nested too deeply; name its parts')
    const line = this.line
    let node
    if (this.word('if')) {
      const test = this.expression()
      if (!this.word('then')) throw this.unexpected('expected "then"')
      const yes = this.expression()
      if (!this.word('else')) throw this.unexpected('expected "else"')
      node = { kind: 'if', line, test, then: yes, else: this.expression() }
    } else {
      node = this.either()
    }
    this.depth--
    return node
  }

  words(word, operand) {
    let left = operand()
    while (this.word(word)) left = { kind: word, line: this.line, left, right: operand() }
    return left
  }

  either() { return this.words('or', () => this.both()) }
  both() { return this.words('and', () => this.negation()) }

  negation() {
    if (!this.word('not')) return this.comparison()
    return { kind: 'not', line: this.line, of: this.nested(() => this.negation()) }
  }

  nested(parse) {
    if (++this.depth > MAX_DEPTH) throw this.error('expression is nested too deeply; name its parts')
    const node = parse()
    this.depth--
    return node
  }

  comparison() {
    const left = this.sum()
    const operator = this.peek(SYMBOL)
    if (operator === '=') throw this.error('compare with ==')
    if (!['==', '!=', '<', '<=', '>', '>='].includes(operator)) return left
    this.position += operator.length
    const node = { kind: operator, line: this.line, left, right: this.sum() }
    if (['==', '!=', '<', '<=', '>', '>='].includes(this.peek(SYMBOL))) throw this.error('join comparisons with "and"')
    return node
  }

  chain(operators, operand) {
    let left = operand()
    for (;;) {
      const operator = this.peek(SYMBOL)
      if (!operators.includes(operator)) return left
      this.position += operator.length
      left = { kind: operator, line: this.line, left, right: operand() }
    }
  }

  sum() { return this.chain(['+', '-'], () => this.product()) }
  product() { return this.chain(['*', '/'], () => this.signed()) }

  signed() {
    if (!this.take('-')) return this.power()
    return { kind: 'negate', line: this.line, of: this.nested(() => this.signed()) }
  }

  power() {
    const base = this.primary()
    if (!this.take('^')) return base
    return { kind: '^', line: this.line, left: base, right: this.nested(() => this.signed()) }
  }

  primary() {
    const line = this.line
    if (this.peek(NUMBER)) return { kind: 'value', line, value: this.number().value }
    if (this.peek(/"/y)) return this.string()
    if (this.take('(')) {
      const inner = this.expression()
      this.expect(')', 'to close the parenthesis')
      return inner
    }
    const name = this.peek(NAME)
    if (name === 'true' || name === 'false') {
      this.position += name.length
      return { kind: 'value', line, value: name === 'true' }
    }
    if (!name || RESERVED.has(name)) throw this.unexpected('expected a value')
    const at = this.line
    this.position += name.length
    if (!this.take('(')) return { kind: 'name', line: at, name }
    const args = []
    do args.push(this.expression()); while (this.take(','))
    this.expect(')', `after the arguments of ${name}`)
    return { kind: 'call', line: at, name, args }
  }
}
