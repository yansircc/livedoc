// Turns parsed statements into a checked program: every name resolves, every
// expression has one type, nothing is circular, and the work is bounded. What
// passes here can only fail at run time on arithmetic (1/0, sqrt(-1)).
import { BUILTINS, COMPARISON, LiveError, describeDomain, display, evaluator, inDomain } from './evaluate.js'
import { SourceError, parseBinding, parseBlock } from './parse.js'
import { controlHTML } from './controls.js'

const MAX_COST = 200000
const TYPE_NAMES = { number: 'a number', string: 'text', boolean: 'true/false' }

// compile takes { blocks: [[{line, text}]], bindings: [{line, text}] } and
// returns { errors } or { program, values, controls }.
export function compile({ blocks, bindings }) {
  const errors = []
  const attempt = run => {
    try {
      return run()
    } catch (error) {
      if (!(error instanceof SourceError)) throw error
      if (!errors.some(known => known.line === error.line && known.message === error.message)) errors.push(error)
      return undefined
    }
  }

  const parsed = blocks.map(parseBlock)
  for (const block of parsed) errors.push(...block.errors)
  const statements = parsed.flatMap(block => block.statements)
  const nodes = bindings.map(binding => attempt(() => parseBinding(binding.text, binding.line)))
  if (errors.length) return fail(errors)

  const inputs = new Map()
  const defs = new Map()
  for (const statement of statements) {
    if (statement.type === 'test') continue
    attempt(() => {
      const earlier = inputs.get(statement.name) || defs.get(statement.name)
      if (earlier) throw new SourceError(statement.line, `"${statement.name}" is already defined on line ${earlier.line}`)
      if (statement.type === 'define') return defs.set(statement.name, statement)
      inputs.set(statement.name, statement)
      if (!inDomain(statement, statement.value)) {
        throw new SourceError(statement.line, `default of "${statement.name}" is outside ${describeDomain(statement)}`)
      }
    })
  }

  const check = checker(inputs, defs)
  const tests = statements.filter(statement => statement.type === 'test')
  // Types are only meaningful once every name resolves and nothing is circular.
  for (const pass of [check.names, check.types]) {
    for (const name of defs.keys()) attempt(() => pass.definition(name))
    for (const node of nodes) attempt(() => pass.binding(node))
    for (const test of tests) attempt(() => pass.test(test))
    if (errors.length) return fail(errors)
  }

  const program = {
    inputs: [...inputs.values()].map(({ type, line, ...input }) => input),
    defs: Object.fromEntries([...defs].map(([name, { params, body }]) => [name, { params, body }])),
    bindings: nodes.map(node => ({ kind: 'text', parts: [{ of: node.of, format: node.format || check.inheritedFormat(node.of) }] })),
  }
  const defaults = Object.fromEntries(program.inputs.map(input => [input.name, input.value]))

  const run = evaluator(program, defaults)
  const values = program.bindings.map((binding, i) => attempt(() => atLine(nodes[i].line, () => run(binding, null))))
  for (const name of defs.keys()) {
    const def = defs.get(name)
    if (!def.params) attempt(() => atLine(def.line, () => run({ kind: 'name', name }, null)))
  }
  for (const test of tests) attempt(() => runTest(program, defaults, test))
  if (errors.length) return fail(errors)

  let index = 0
  const controls = parsed.map(block => block.statements
    .filter(statement => statement.type === 'input')
    .map(input => controlHTML(input, index++)).join(''))
  // Lines only serve diagnostics; the reader's copy does without them.
  return { program: JSON.stringify(program, (key, value) => key === 'line' && typeof value === 'number' ? undefined : value), values, controls }
}

function fail(errors) {
  return { errors: errors.map(({ line, message }) => ({ line, message })).sort((a, b) => a.line - b.line) }
}

function atLine(line, run) {
  try {
    return run()
  } catch (error) {
    if (error instanceof LiveError) throw new SourceError(line, `cannot compute with the default inputs: ${error.message}`)
    throw error
  }
}

function runTest(program, defaults, test) {
  const values = { ...defaults, ...Object.fromEntries(test.given.map(({ name, value }) => [name, value])) }
  const run = evaluator(program, values)
  const { expression } = test
  let passed
  try {
    passed = run(expression, null)
  } catch (error) {
    if (error instanceof LiveError) throw new SourceError(test.line, `test failed: ${error.message}`)
    throw error
  }
  if (passed) return
  if (!(expression.kind in COMPARISON)) throw new SourceError(test.line, 'test failed: the condition is false')
  const show = node => JSON.stringify(run(node, null))
  throw new SourceError(test.line, `test failed: left side is ${show(expression.left)}, right side is ${show(expression.right)}`)
}

// ─── checking ───────────────────────────────────────────────────────────

function checker(inputs, defs) {
  const costs = new Map() // name → cost, or null while being visited
  const types = new Map() // name or name(argument types) → type
  const path = []

  // Resolves names, rejects cycles, and bounds the work of one evaluation.
  // Values are computed once; each call costs its whole body again.
  function cost(node, params) {
    let total = 1
    visit(node, child => { total += cost(child, params) })
    if (node.kind === 'name' && !params?.includes(node.name)) {
      if (inputs.has(node.name)) return total
      const def = defs.get(node.name)
      if (!def) throw new SourceError(node.line, unknown(node.name))
      if (def.params) throw new SourceError(node.line, `"${node.name}" is a function; call it with (${def.params.join(', ')})`)
      definitionCost(node.name, node.line)
    }
    if (node.kind === 'call' && !Object.hasOwn(BUILTINS, node.name)) {
      const def = defs.get(node.name)
      if (!def?.params) {
        throw new SourceError(node.line, def || inputs.has(node.name) || params?.includes(node.name)
          ? `"${node.name}" is a value, not a function` : unknown(node.name))
      }
      total += definitionCost(node.name, node.line)
    }
    if (total > MAX_COST) throw new SourceError(node.line, 'too much repeated computation; store intermediate results in named values')
    return total
  }

  function definitionCost(name, line) {
    if (costs.get(name) === null) {
      throw new SourceError(line, `circular definition: ${[...path.slice(path.indexOf(name)), name].join(' → ')}`)
    }
    if (!costs.has(name)) {
      const { params, body } = defs.get(name)
      costs.set(name, null)
      path.push(name)
      try {
        costs.set(name, cost(body, params))
      } finally {
        path.pop()
        if (costs.get(name) === null) costs.set(name, 1)
      }
    }
    return costs.get(name)
  }

  function unknown(name) {
    const known = [...inputs.keys(), ...defs.keys()]
    return `"${name}" is not defined${known.length ? `; defined names: ${known.slice(0, 12).join(', ')}${known.length > 12 ? ', …' : ''}` : ''}`
  }

  function want(node, locals, type, what) {
    const actual = typeOf(node, locals)
    if (actual !== type) throw new SourceError(node.line, `${what} needs ${TYPE_NAMES[type]}, but this is ${TYPE_NAMES[actual]}`)
    return type
  }

  function typeOf(node, locals) {
    switch (node.kind) {
      case 'value':
        return typeof node.value
      case 'name':
        if (locals?.has(node.name)) return locals.get(node.name)
        if (inputs.has(node.name)) return typeof inputs.get(node.name).value
        if (!types.has(node.name)) types.set(node.name, typeOf(defs.get(node.name).body, null))
        return types.get(node.name)
      case 'call': {
        const builtin = Object.hasOwn(BUILTINS, node.name) ? BUILTINS[node.name] : null
        const params = builtin ? null : defs.get(node.name).params
        const [least, most] = builtin ? builtin.arity : [params.length, params.length]
        if (node.args.length < least || node.args.length > most) {
          throw new SourceError(node.line, `${node.name} takes ${least === most ? least : most === Infinity ? `${least} or more` : `${least} to ${most}`} argument(s), not ${node.args.length}`)
        }
        if (builtin) {
          for (const arg of node.args) want(arg, locals, 'number', node.name)
          return 'number'
        }
        const actual = node.args.map(arg => typeOf(arg, locals))
        const key = `${node.name}(${actual.join()})`
        if (!types.has(key)) types.set(key, typeOf(defs.get(node.name).body, new Map(params.map((param, i) => [param, actual[i]]))))
        return types.get(key)
      }
      case 'negate':
        return want(node.of, locals, 'number', '"-"')
      case 'not':
        return want(node.of, locals, 'boolean', '"not"')
      case 'and':
      case 'or':
        want(node.left, locals, 'boolean', `"${node.kind}"`)
        return want(node.right, locals, 'boolean', `"${node.kind}"`)
      case 'if': {
        want(node.test, locals, 'boolean', '"if"')
        const yes = typeOf(node.then, locals)
        const no = typeOf(node.else, locals)
        if (yes !== no) throw new SourceError(node.line, `"then" gives ${TYPE_NAMES[yes]} but "else" gives ${TYPE_NAMES[no]}`)
        return yes
      }
      case 'text':
        for (const part of node.parts) if (typeof part !== 'string') formatted(part, locals)
        return 'string'
      case '==':
      case '!=': {
        const left = typeOf(node.left, locals)
        const right = typeOf(node.right, locals)
        if (left !== right) throw new SourceError(node.line, `cannot compare ${TYPE_NAMES[left]} with ${TYPE_NAMES[right]}`)
        return 'boolean'
      }
      default: {
        const hint = node.kind === '+' ? '"+" (join text with "{{a}}{{b}}")' : `"${node.kind}"`
        want(node.left, locals, 'number', hint)
        want(node.right, locals, 'number', hint)
        return node.kind in COMPARISON ? 'boolean' : 'number'
      }
    }
  }

  function formatted(part, locals) {
    const type = typeOf(part.of, locals)
    if (type === 'boolean') throw new SourceError(part.line, 'true/false has no text of its own; write if … then "…" else "…"')
    if (part.format && type !== 'number') throw new SourceError(part.line, `format "${part.format}" needs a number, but this is ${TYPE_NAMES[type]}`)
  }

  return {
    // A percentage input shows as one wherever it is quoted directly.
    inheritedFormat: node => node.kind === 'name' && inputs.get(node.name)?.percent ? '%' : '',
    names: {
      definition: name => definitionCost(name, defs.get(name).line),
      binding: node => cost(node.of, null),
      test: ({ expression }) => cost(expression, null),
    },
    types: {
      // Parameters get their types from each call.
      definition: name => defs.get(name).params || typeOf({ kind: 'name', name }, null),
      binding: node => formatted(node, null),
      test: checkTest,
    },
  }

  function checkTest({ line, expression, given }) {
    want(expression, null, 'boolean', 'test')
    for (const { name, value } of given) {
      const input = inputs.get(name)
      if (!input) throw new SourceError(line, `"${name}" is not an input; "with" only sets inputs`)
      if (!inDomain(input, value)) throw new SourceError(line, `${JSON.stringify(value)} is not allowed for "${name}"${describeDomain(input) && ` (${describeDomain(input)})`}`)
    }
  }
}

function visit(node, each) {
  for (const key of ['left', 'right', 'of', 'test', 'then', 'else']) if (node[key]) each(node[key])
  for (const arg of node.args || []) each(arg)
  for (const part of node.parts || []) if (typeof part !== 'string') each(part.of)
}
