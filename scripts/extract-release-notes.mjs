import fs from 'node:fs'
import path from 'node:path'

const repoRoot = process.cwd()
const changelogPath = path.join(repoRoot, 'CHANGELOG.md')
const versionFilePath = path.join(repoRoot, 'VERSION')

function parseArgs(argv) {
  const opts = { version: '', out: '', validateCurrent: false }
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '--validate-current') {
      opts.validateCurrent = true
    } else if (arg === '--version' && i + 1 < argv.length) {
      opts.version = argv[i + 1]
      i += 1
    } else if (arg === '--out' && i + 1 < argv.length) {
      opts.out = argv[i + 1]
      i += 1
    }
  }
  return opts
}

function normalizeBaseVersion(raw) {
  const cleaned = String(raw || '').trim().replace(/^v/i, '')
  const match = /^(\d+\.\d+\.\d+)/.exec(cleaned)
  if (!match) {
    throw new Error(`Invalid SemVer version "${raw}" (expected X.Y.Z).`)
  }
  return match[1]
}

function extractSection(markdown, baseVersion) {
  const lines = markdown.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n')
  const headingRe = new RegExp(`^##\\s+v?${baseVersion.replace(/\./g, '\\.')}\\s*$`)

  let startIdx = -1
  let endIdx = lines.length
  for (let i = 0; i < lines.length; i += 1) {
    const trimmed = lines[i].trim()
    if (startIdx === -1) {
      if (headingRe.test(trimmed)) {
        startIdx = i + 1
      }
    } else if (/^##\s+/.test(trimmed)) {
      endIdx = i
      break
    }
  }

  if (startIdx === -1) {
    throw new Error(`Missing release notes section "## v${baseVersion}" in CHANGELOG.md.`)
  }

  const body = lines.slice(startIdx, endIdx).join('\n').trim()
  if (!body) {
    throw new Error(`Release notes section "## v${baseVersion}" in CHANGELOG.md is empty.`)
  }

  validateBilingualConcise(body, baseVersion)
  return body
}

function validateBilingualConcise(body, baseVersion) {
  const sections = { es: [], en: [] }
  let active = ''
  for (const rawLine of body.split('\n')) {
    const line = rawLine.trim()
    if (/^###\s+espa[ñn]ol$/i.test(line)) {
      active = 'es'
      continue
    }
    if (/^###\s+english$/i.test(line)) {
      active = 'en'
      continue
    }
    if (active && line.startsWith('- ') && line.slice(2).trim().length > 0) {
      sections[active].push(line.slice(2).trim())
    }
  }

  if (sections.es.length === 0) {
    throw new Error(`CHANGELOG.md "## v${baseVersion}" must contain "### Español" with at least one bullet.`)
  }
  if (sections.en.length === 0) {
    throw new Error(`CHANGELOG.md "## v${baseVersion}" must contain "### English" with at least one bullet.`)
  }
}

try {
  const opts = parseArgs(process.argv.slice(2))
  if (!fs.existsSync(changelogPath)) {
    throw new Error('CHANGELOG.md not found in repository root.')
  }
  const changelog = fs.readFileSync(changelogPath, 'utf8')

  let targetRaw = opts.version
  if (opts.validateCurrent || !targetRaw) {
    if (!fs.existsSync(versionFilePath)) {
      throw new Error('VERSION file not found in repository root.')
    }
    targetRaw = fs.readFileSync(versionFilePath, 'utf8').trim()
  }

  const baseVersion = normalizeBaseVersion(targetRaw)
  const extracted = extractSection(changelog, baseVersion)

  if (opts.out) {
    const outPath = path.resolve(repoRoot, opts.out)
    fs.mkdirSync(path.dirname(outPath), { recursive: true })
    fs.writeFileSync(outPath, `${extracted}\n`, 'utf8')
    console.log(`OK: Extracted curated release notes for v${baseVersion} -> ${opts.out}`)
  } else if (opts.validateCurrent) {
    console.log(`OK: Validated bilingual curated release notes for v${baseVersion} in CHANGELOG.md.`)
  } else {
    process.stdout.write(`${extracted}\n`)
  }
} catch (err) {
  console.error(`ERROR: ${err instanceof Error ? err.message : String(err)}`)
  process.exit(1)
}
