// Turns two directories of same-named reports into anonymous A/B pairs.
// Readers get only <out>/readers; <out>/organizer/key.json says which is which.
import { randomInt } from 'node:crypto'
import { copyFileSync, existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const [dirA, dirB, out] = process.argv.slice(2)
if (!dirA || !dirB || !out) fail('usage: node examples/blind-review.mjs <dir-a> <dir-b> <new-out-dir>')
if (existsSync(out) && readdirSync(out).length > 0) fail(`${out} is not empty; refusing to overwrite a review in progress`)

const reports = dir => readdirSync(dir).filter(name => name.endsWith('.html')).sort()
const names = reports(dirA)
if (names.length === 0) fail(`${dirA} has no .html reports`)
if (names.join('\n') !== reports(dirB).join('\n')) fail(`${dirA} and ${dirB} must contain the same report names`)

const readers = join(out, 'readers')
const organizer = join(out, 'organizer')
mkdirSync(readers, { recursive: true })
mkdirSync(organizer, { recursive: true })

const key = names.map((name, index) => {
  const pair = String(index + 1).padStart(2, '0')
  const sides = randomInt(2) === 0 ? [dirA, dirB] : [dirB, dirA]
  const files = { 甲: join(sides[0], name), 乙: join(sides[1], name) }
  for (const [label, source] of Object.entries(files)) copyFileSync(source, join(readers, `${pair}-${label}.html`))
  return { pair, report: name, ...files }
})
writeFileSync(join(organizer, 'key.json'), JSON.stringify(key, null, 2) + '\n')

const guide = readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'blind-review.md'), 'utf8')
const form = guide.match(/<!-- form -->\n([\s\S]*?)<!-- \/form -->/)
if (!form) fail('blind-review.md lost its <!-- form --> block')
writeFileSync(join(readers, '问卷.md'), key.map(({ pair }) => form[1].replaceAll('{pair}', pair)).join('\n'))
console.log(`wrote ${key.length} pair(s) to ${out}; send readers only ${readers}`)

function fail(message) {
  console.error(message)
  process.exit(2)
}
