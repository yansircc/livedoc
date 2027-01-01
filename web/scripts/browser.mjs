import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { spawn } from 'node:child_process'
import { fileURLToPath, pathToFileURL } from 'node:url'

// Profiles live in the (gitignored) work tree so parallel checkouts never share
// state; Chrome picks a free port and reports it in the profile.
const workDir = fileURLToPath(new URL('../../dist/test/', import.meta.url))

export async function withBrowserPage(htmlPath, fn) {
  const chrome = process.env.CHROME_BIN || findChrome()
  if (!chrome) {
    throw new Error('Chrome is required for the browser check. Set CHROME_BIN=/path/to/chrome.')
  }

  mkdirSync(workDir, { recursive: true })
  const userDataDir = mkdtempSync(join(workDir, 'chrome-'))
  const proc = spawn(chrome, [
    '--headless=new',
    '--disable-gpu',
    '--no-first-run',
    '--no-default-browser-check',
    '--remote-debugging-port=0',
    `--user-data-dir=${userDataDir}`,
    pathToFileURL(resolve(htmlPath)).href,
  ], { stdio: 'ignore' })

  let ws
  try {
    const page = await waitForPage(userDataDir)
    ws = new WebSocket(page.webSocketDebuggerUrl)
    await new Promise((resolve, reject) => {
      ws.onopen = resolve
      ws.onerror = reject
    })

    let seq = 0
    const pending = new Map()
    // A lost connection fails whatever is waiting instead of hanging it.
    ws.onclose = () => {
      for (const { reject } of pending.values()) reject(new Error('Chrome closed the connection'))
      pending.clear()
    }
    const events = []
    ws.onmessage = event => {
      const msg = JSON.parse(event.data)
      if (msg.method) events.push(msg)
      if (!msg.id || !pending.has(msg.id)) return
      const { resolve, reject } = pending.get(msg.id)
      pending.delete(msg.id)
      msg.error ? reject(new Error(JSON.stringify(msg.error))) : resolve(msg.result)
    }
    const send = (method, params = {}) => {
      const id = ++seq
      ws.send(JSON.stringify({ id, method, params }))
      return new Promise((resolve, reject) => pending.set(id, { resolve, reject }))
    }

    await send('Runtime.enable')
    const result = await fn({ send, sleep, events })
    try {
      await send('Browser.close')
    } catch {}
    return result
  } finally {
    if (ws) ws.close()
    await sleep(200)
    if (!proc.killed) proc.kill()
    rmSync(userDataDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 })
  }
}

async function waitForPage(userDataDir) {
  for (let i = 0; i < 100; i++) {
    try {
      const port = readFileSync(join(userDataDir, 'DevToolsActivePort'), 'utf8').split('\n')[0]
      const targets = await getJson(port, '/json/list')
      const page = targets.find(target => target.type === 'page')
      if (page) return page
    } catch {}
    await sleep(100)
  }
  throw new Error('Chrome did not expose a page target')
}

async function getJson(port, path) {
  const response = await fetch(`http://127.0.0.1:${port}${path}`)
  return response.json()
}

function findChrome() {
  const candidates = [
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
    '/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
  ]
  return candidates.find(candidate => existsSync(candidate))
}

function sleep(ms) {
  return new Promise(resolve => setTimeout(resolve, ms))
}
