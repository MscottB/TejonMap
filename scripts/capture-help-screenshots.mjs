#!/usr/bin/env node
/**
 * Captures 12 real UI screenshots of TejonMap running in Vite dev mode with the
 * dev-only capture demo dataset (?tejon_capture=1), then copies them into both
 * frontend/src/assets/help/ and site/assets/screenshots/.
 */
import { spawn, spawnSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, statSync } from 'node:fs'
import http from 'node:http'
import { join, resolve } from 'node:path'

const ROOT = resolve(import.meta.dirname, '..')
const FRONTEND_DIR = join(ROOT, 'frontend')
const APP_ASSETS_DIR = join(FRONTEND_DIR, 'src', 'assets', 'help')
const SITE_ASSETS_DIR = join(ROOT, 'site', 'assets', 'screenshots')
const PORT = 4173
const BASE_URL = `http://127.0.0.1:${PORT}`

const SHOTS = [
  { file: '01-servers-audit.png', query: '?tejon_capture=1&tab=servers' },
  { file: '02-map-topology.png', query: '?tejon_capture=1&tab=map' },
  { file: '03-explorer-permissions.png', query: '?tejon_capture=1&tab=explorer' },
  { file: '04-logbook-hub.png', query: '?tejon_capture=1&tab=logbook' },
  { file: '05-queries-ro.png', query: '?tejon_capture=1&tab=queries' },
  { file: '06-context-ai.png', query: '?tejon_capture=1&tab=context' },
  { file: '07-bundle-workspaces.png', query: '?tejon_capture=1&tab=servers&modal=bundle' },
  { file: '08-updates-governance.png', query: '?tejon_capture=1&tab=servers&modal=updates' },
  { file: '09-access-governance.png', query: '?tejon_capture=1&tab=access' },
  { file: '10-history-drift.png', query: '?tejon_capture=1&tab=history' },
  { file: '11-applications-services.png', query: '?tejon_capture=1&tab=applications' },
  { file: '12-reports.png', query: '?tejon_capture=1&tab=reports' },
]

function findBrowser() {
  const candidates = [
    process.env.TEJON_BROWSER,
    'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    'C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe',
    'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
    'C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe',
  ].filter(Boolean)
  for (const candidate of candidates) {
    if (existsSync(candidate)) return candidate
  }
  throw new Error('No headless Chromium/Chrome/Edge browser found on this machine.')
}

function waitForServer(url, timeoutMs = 20000) {
  const start = Date.now()
  return new Promise((resolveReady, rejectReady) => {
    const attempt = () => {
      const req = http.get(url, (res) => {
        res.resume()
        if (res.statusCode && res.statusCode < 500) {
          resolveReady()
          return
        }
        retry()
      })
      req.on('error', retry)
      req.setTimeout(1500, () => {
        req.destroy()
        retry()
      })
    }
    const retry = () => {
      if (Date.now() - start > timeoutMs) {
        rejectReady(new Error(`Timed out waiting for Vite server at ${url}`))
        return
      }
      setTimeout(attempt, 350)
    }
    attempt()
  })
}

function killTree(child) {
  if (!child || !child.pid) return
  if (process.platform === 'win32') {
    spawnSync('taskkill', ['/PID', String(child.pid), '/T', '/F'], { stdio: 'ignore' })
  } else {
    try {
      child.kill('SIGTERM')
    } catch {
      // ignore
    }
  }
}

async function main() {
  const browser = findBrowser()
  mkdirSync(APP_ASSETS_DIR, { recursive: true })
  mkdirSync(SITE_ASSETS_DIR, { recursive: true })

  console.log(`[capture] Using browser: ${browser}`)
  const viteBin = join(FRONTEND_DIR, 'node_modules', 'vite', 'bin', 'vite.js')
  const vite = spawn(process.execPath, [viteBin, '--host', '127.0.0.1', '--port', String(PORT), '--strictPort'], {
    cwd: FRONTEND_DIR,
    stdio: ['ignore', 'pipe', 'pipe'],
  })

  let viteStderr = ''
  vite.stderr.on('data', (chunk) => {
    viteStderr += chunk.toString()
  })

  try {
    await waitForServer(BASE_URL)
    console.log(`[capture] Vite ready at ${BASE_URL}`)

    for (const shot of SHOTS) {
      const appOut = join(APP_ASSETS_DIR, shot.file)
      const siteOut = join(SITE_ASSETS_DIR, shot.file)
      const url = `${BASE_URL}/${shot.query}`

      const res = spawnSync(
        browser,
        [
          '--headless=new',
          '--disable-gpu',
          '--no-first-run',
          '--no-default-browser-check',
          '--hide-scrollbars',
          '--force-device-scale-factor=1',
          '--window-size=1280,800',
          '--virtual-time-budget=5500',
          `--screenshot=${appOut}`,
          url,
        ],
        { stdio: 'pipe', encoding: 'utf8', timeout: 30000 }
      )

      if (res.status !== 0) {
        throw new Error(`Browser failed for ${shot.file} (exit ${res.status}): ${res.stderr || res.stdout}`)
      }
      if (!existsSync(appOut)) {
        throw new Error(`Expected screenshot not written: ${appOut}`)
      }
      const size = statSync(appOut).size
      if (size < 15 * 1024) {
        throw new Error(`Screenshot ${shot.file} is unexpectedly small (${size} bytes); possible blank render.`)
      }

      copyFileSync(appOut, siteOut)
      console.log(`[capture] OK ${shot.file} (${Math.round(size / 1024)} KB)`)
    }
  } catch (err) {
    if (viteStderr.trim()) {
      console.error(`[capture] Vite stderr:\n${viteStderr.trim()}`)
    }
    throw err
  } finally {
    killTree(vite)
  }

  console.log(`[capture] All ${SHOTS.length} screenshots captured and synced to frontend/src/assets/help/ and site/assets/screenshots/.`)
}

main().catch((err) => {
  console.error(`[capture] ERROR: ${err.message}`)
  process.exit(1)
})
