import fs from 'node:fs'
import path from 'node:path'

const repoRoot = process.cwd()
const apiTsPath = path.join(repoRoot, 'frontend', 'src', 'types', 'api.ts')
const dtsPath = path.join(repoRoot, 'frontend', 'wailsjs', 'go', 'app', 'Service.d.ts')
const fromGo = process.argv.includes('--from-go')

function extractInterfaceBlock(source, ifaceName) {
  const startRe = new RegExp(`(?:export\\s+)?interface\\s+${ifaceName}\\s*\\{`)
  const m = startRe.exec(source)
  if (!m) {
    throw new Error(`Could not find interface ${ifaceName} in ${apiTsPath}`)
  }
  let depth = 1
  let i = m.index + m[0].length
  while (i < source.length && depth > 0) {
    if (source[i] === '{') depth += 1
    else if (source[i] === '}') depth -= 1
    i += 1
  }
  return source.slice(m.index + m[0].length, i - 1)
}

function countParams(paramListRaw) {
  const trimmed = paramListRaw.trim()
  if (!trimmed) return 0
  let depth = 0
  let commas = 0
  for (const ch of trimmed) {
    if (ch === '<' || ch === '(' || ch === '{' || ch === '[') depth += 1
    else if (ch === '>' || ch === ')' || ch === '}' || ch === ']') depth -= 1
    else if (ch === ',' && depth === 0) commas += 1
  }
  return commas + 1
}

// shortcut: regex [^()]* skips methods with function-typed parameters; upgrade to balanced-paren scan if such a binding is added
function parseTsMethods(blockText) {
  const cleaned = blockText.replace(/\r/g, '').replace(/\n/g, ' ')
  const methods = new Map()
  const re = /([A-Za-z0-9_]+)\s*\(([^()]*)\)\s*:/g
  let match
  while ((match = re.exec(cleaned)) !== null) {
    const [, name, params] = match
    if (name && params !== undefined) {
      methods.set(name, countParams(params))
    }
  }
  return methods
}

function countGoParams(paramListRaw) {
  const trimmed = paramListRaw.trim()
  if (!trimmed) return 0
  let count = 0
  let depth = 0
  let current = ''
  const parts = []
  for (const ch of trimmed) {
    if (ch === '(' || ch === '[' || ch === '{') depth += 1
    else if (ch === ')' || ch === ']' || ch === '}') depth -= 1
    if (ch === ',' && depth === 0) {
      parts.push(current.trim())
      current = ''
    } else {
      current += ch
    }
  }
  if (current.trim()) parts.push(current.trim())
  // Track grouped Go params like "a, b string" in reverse.
  for (let i = parts.length - 1; i >= 0; i -= 1) {
    const seg = parts[i]
    if (!seg) continue
    count += 1
  }
  return count
}

function parseGoServiceMethods(appDir) {
  const methods = new Map()
  for (const file of fs.readdirSync(appDir)) {
    if (!file.endsWith('.go') || file.endsWith('_test.go')) continue
    const content = fs.readFileSync(path.join(appDir, file), 'utf8')
    const re = /func\s+\([a-zA-Z0-9_]+\s+\*Service\)\s+([A-Z][A-Za-z0-9_]*)\(([^)]*)\)/g
    let match
    while ((match = re.exec(content)) !== null) {
      const [, name, params] = match
      if (name && params !== undefined) {
        methods.set(name, countGoParams(params))
      }
    }
  }
  return methods
}

const apiSource = fs.readFileSync(apiTsPath, 'utf8')
const expected = parseTsMethods(extractInterfaceBlock(apiSource, 'WailsServiceProxy'))

if (expected.size === 0) {
  console.error('ERROR: No methods found in WailsServiceProxy interface.')
  process.exit(1)
}

const targetMethods = fromGo
  ? parseGoServiceMethods(path.join(repoRoot, 'internal', 'app'))
  : (() => {
      if (!fs.existsSync(dtsPath)) {
        throw new Error(`Missing generated bindings at ${dtsPath}. Run 'wails generate module' or pass '--from-go'.`)
      }
      const dtsSource = fs.readFileSync(dtsPath, 'utf8')
      const fnBlockRe = /export\s+function\s+([A-Za-z0-9_]+)\(([^)]*)\)/g
      const found = new Map()
      let m
      while ((m = fnBlockRe.exec(dtsSource)) !== null) {
        if (m[1] && m[2] !== undefined) found.set(m[1], countParams(m[2]))
      }
      return found
    })()

const errors = []
for (const [name, arity] of expected.entries()) {
  if (!targetMethods.has(name)) {
    errors.push(`Missing method '${name}' on target bindings.`)
    continue
  }
  const actualArity = targetMethods.get(name)
  if (actualArity !== arity) {
    errors.push(`Arity mismatch for '${name}': api.ts expects ${arity}, target has ${actualArity}.`)
  }
}

if (errors.length > 0) {
  console.error(`Wails binding drift detected (${errors.length} issue(s)):`)
  for (const err of errors) console.error(`  - ${err}`)
  process.exit(1)
}

console.log(`OK: Verified ${expected.size} Wails Service bindings (${fromGo ? 'Go source' : 'generated .d.ts'}).`)
