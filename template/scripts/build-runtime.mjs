import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build } from 'vite'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const dist = join(root, 'dist')
const assets = join(dist, 'assets')

const packs = [
  ['reactive', 'src/packs/reactive.js'],
  ['diagram-dagre', 'src/packs/diagram-dagre.js'],
  ['diagram-quadrant', 'src/packs/diagram-quadrant.js'],
  ['diagram-sequence', 'src/packs/diagram-sequence.js'],
  ['core', 'src/packs/core.js'],
]

rmSync(dist, { recursive: true, force: true })
mkdirSync(assets, { recursive: true })

for (const [name, entry] of packs) {
  const outDir = join(dist, `.build-${name}`)
  await build({
    root,
    configFile: false,
    logLevel: 'warn',
    build: {
      outDir,
      emptyOutDir: true,
      target: 'es2022',
      minify: 'esbuild',
      cssCodeSplit: false,
      assetsInlineLimit: 100000000,
      lib: {
        entry: resolve(root, entry),
        name: globalName(name),
        formats: ['iife'],
        fileName: () => `${name}.js`,
      },
    },
  })
  copyFirst(outDir, '.js', join(assets, `${name}.js`))
  copyOptional(outDir, '.css', join(assets, `${name}.css`))
  rmSync(outDir, { recursive: true, force: true })
}

copyKaTeXRenderer()

// The shell is index.html with the dev entry swapped for the render-time slots.
const shell = readFileSync(join(root, 'index.html'), 'utf8')
writeFileSync(join(dist, 'index.html'), replaceOnce(
  replaceOnce(shell, '</head>', '  <style>__REPORT_CSS__</style>\n</head>'),
  '  <script type="module" src="/src/packs/core.js"></script>',
  '__REPORT_RUNTIME__',
))

function replaceOnce(source, search, replacement) {
  if (source.split(search).length !== 2) throw new Error(`index.html must contain exactly one ${search}`)
  return source.replace(search, () => replacement)
}

function copyFirst(dir, suffix, target) {
  const found = findFiles(dir).filter(path => path.endsWith(suffix)).sort()
  if (found.length === 0) throw new Error(`missing ${suffix} output in ${dir}`)
  cpSync(found[0], target)
}

function copyOptional(dir, suffix, target) {
  const found = findFiles(dir).filter(path => path.endsWith(suffix)).sort()
  if (found.length > 0) cpSync(found[0], target)
}

function findFiles(dir) {
  const out = []
  for (const name of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, name.name)
    if (name.isDirectory()) out.push(...findFiles(path))
    else out.push(path)
  }
  return out
}

function globalName(name) {
  return 'LRH_' + name.replace(/[^A-Za-z0-9]/g, '_').toUpperCase()
}

function copyKaTeXRenderer() {
  const katexDist = join(root, 'node_modules', 'katex', 'dist')
  cpSync(join(katexDist, 'katex.min.js'), join(assets, 'katex.min.js'))
  cpSync(join(katexDist, 'contrib', 'mhchem.min.js'), join(assets, 'mhchem.min.js'))
}
