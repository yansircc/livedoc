// Builds the assets the Go binary embeds: engine.js runs at render time,
// reader.js and style.css go into every document, KaTeX only validates and
// renders formulas at render time.
import { cpSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'
import { compile } from 'sass'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const out = resolve(root, '../internal/livedoc/assets')
rmSync(out, { recursive: true, force: true })
mkdirSync(out, { recursive: true })

const shared = { absWorkingDir: root, bundle: true, minify: true, format: 'iife', charset: 'utf8', legalComments: 'none', logLevel: 'warning' }
await Promise.all([
  build({ ...shared, entryPoints: ['src/engine.js'], outfile: join(out, 'engine.js'), target: 'es2020' }),
  build({ ...shared, entryPoints: ['src/reader.js'], outfile: join(out, 'reader.js'), target: 'es2022' }),
])
const css = compile(join(root, 'src/styles/main.scss'), { style: 'compressed', charset: false }).css
writeFileSync(join(out, 'style.css'), css)
const katex = join(root, 'node_modules/katex/dist')
cpSync(join(katex, 'katex.min.js'), join(out, 'katex.min.js'))
cpSync(join(katex, 'contrib/mhchem.min.js'), join(out, 'mhchem.min.js'))
