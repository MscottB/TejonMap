import fs from 'node:fs'
import path from 'node:path'

const repoRoot = process.cwd()
const siteDir = path.join(repoRoot, 'site')

function fail(msg) {
  console.error(`ERROR: ${msg}`)
  process.exitCode = 1
}

const manifestPath = path.join(siteDir, 'i18n', 'locales.json')
const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf8'))

if (!manifest.defaultLocale || !Array.isArray(manifest.locales) || manifest.locales.length < 2) {
  fail('site/i18n/locales.json must declare defaultLocale and at least 2 locales')
}

const dicts = new Map()
for (const entry of manifest.locales) {
  const filePath = path.join(siteDir, entry.file)
  if (!fs.existsSync(filePath)) {
    fail(`Missing locale file: ${entry.file}`)
    continue
  }
  const parsed = JSON.parse(fs.readFileSync(filePath, 'utf8'))
  dicts.set(entry.code, parsed)
}

const baseDict = dicts.get(manifest.defaultLocale)
if (!baseDict) {
  fail(`Default locale "${manifest.defaultLocale}" dictionary could not be loaded`)
} else {
  const baseKeys = Object.keys(baseDict).sort()
  for (const [code, dict] of dicts.entries()) {
    const keys = Object.keys(dict).sort()
    const missing = baseKeys.filter((k) => !(k in dict))
    const extra = keys.filter((k) => !(k in baseDict))
    if (missing.length > 0) {
      fail(`Locale "${code}" is missing keys: ${missing.join(', ')}`)
    }
    if (extra.length > 0) {
      fail(`Locale "${code}" has extra keys: ${extra.join(', ')}`)
    }
    for (const k of keys) {
      if (typeof dict[k] !== 'string' || dict[k].trim().length === 0) {
        fail(`Locale "${code}" has empty/non-string value for "${k}"`)
      }
    }
  }
}

const htmlFiles = fs
  .readdirSync(siteDir)
  .filter((name) => name.endsWith('.html'))
  .sort()

if (htmlFiles.length === 0) {
  fail('No HTML files found in site/')
}

let totalBindings = 0
let totalImages = 0

for (const htmlFile of htmlFiles) {
  const html = fs.readFileSync(path.join(siteDir, htmlFile), 'utf8')
  const dataI18nMatches = [...html.matchAll(/data-i18n="([^"]+)"/g)].map((m) => m[1])
  totalBindings += dataI18nMatches.length

  if (baseDict) {
    for (const key of dataI18nMatches) {
      if (!(key in baseDict)) {
        fail(`site/${htmlFile} references missing data-i18n key "${key}"`)
      }
    }
  }

  const dataAttrMatches = [...html.matchAll(/data-i18n-attr="([^"]+)"/g)].map((m) => m[1])
  if (baseDict) {
    for (const spec of dataAttrMatches) {
      for (const pair of spec.split(',')) {
        const [, key] = pair.split(':').map((s) => s.trim())
        if (!key || !(key in baseDict)) {
          fail(`site/${htmlFile} references invalid data-i18n-attr key "${pair}"`)
        }
      }
    }
  }

  if (/\son[a-z]+\s*=/i.test(html)) {
    fail(`site/${htmlFile} must not contain inline event handlers`)
  }

  const imgSrcMatches = [...html.matchAll(/<img\b[^>]*\bsrc="([^"]+)"/gi)].map((m) => m[1])
  for (const src of imgSrcMatches) {
    if (src.startsWith('assets/')) {
      totalImages += 1
      const imgPath = path.join(siteDir, src)
      if (!fs.existsSync(imgPath)) {
        fail(`site/${htmlFile} references missing asset "${src}"`)
      }
    }
  }
}

const appJs = fs.readFileSync(path.join(siteDir, 'app.js'), 'utf8')
if (/\binnerHTML\b/i.test(appJs)) {
  fail('site/app.js must not use innerHTML')
}

const versionPath = path.join(siteDir, 'version.json')
JSON.parse(fs.readFileSync(versionPath, 'utf8'))

if (!process.exitCode) {
  console.log(
    `OK: Validated ${dicts.size} site locales (${Object.keys(baseDict || {}).length} keys each), ${htmlFiles.length} HTML pages (${htmlFiles.join(', ')}), ${totalBindings} bindings, and ${totalImages} local assets.`
  )
}
