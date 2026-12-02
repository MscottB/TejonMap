const STORAGE_KEY = 'tejonmap.site.locale'

const dictCache = new Map()
let manifestData = {
  defaultLocale: 'es',
  locales: [{ code: 'es', nativeName: 'Español', file: 'i18n/es.json' }],
}

async function fetchJson(url) {
  const res = await fetch(url, { cache: 'no-cache' })
  if (!res.ok) {
    throw new Error(`HTTP ${res.status} loading ${url}`)
  }
  return res.json()
}

function normalizeCode(raw, availableCodes, fallback) {
  const cleaned = String(raw || '')
    .trim()
    .toLowerCase()
    .replace(/_/g, '-')
  if (!cleaned) return fallback
  if (availableCodes.includes(cleaned)) return cleaned
  const base = cleaned.split('-')[0]
  if (base && availableCodes.includes(base)) return base
  return fallback
}

function detectInitialLocale() {
  const availableCodes = manifestData.locales.map((l) => l.code)
  const fallback = manifestData.defaultLocale || 'es'

  const params = new URLSearchParams(window.location.search)
  const fromQuery = params.get('lang')
  if (fromQuery) {
    return normalizeCode(fromQuery, availableCodes, fallback)
  }

  try {
    const fromStorage = window.localStorage.getItem(STORAGE_KEY)
    if (fromStorage) {
      return normalizeCode(fromStorage, availableCodes, fallback)
    }
  } catch {
    // Ignore storage errors
  }

  if (navigator.language) {
    return normalizeCode(navigator.language, availableCodes, fallback)
  }
  return fallback
}

async function loadDictionary(code) {
  if (dictCache.has(code)) return dictCache.get(code)
  const entry = manifestData.locales.find((l) => l.code === code)
  if (!entry) return null
  const loaded = await fetchJson(entry.file)
  dictCache.set(code, loaded)
  return loaded
}

function applyTranslations(code, dict, fallbackDict) {
  const t = (key) => (dict && dict[key]) || (fallbackDict && fallbackDict[key]) || ''

  document.documentElement.lang = code
  const titleText = t('meta.title')
  if (titleText) {
    document.title = titleText
  }
  const metaDesc = document.querySelector('meta[name="description"]')
  const descText = t('meta.description')
  if (metaDesc && descText) {
    metaDesc.setAttribute('content', descText)
  }

  document.querySelectorAll('[data-i18n]').forEach((el) => {
    const key = el.getAttribute('data-i18n')
    const val = key ? t(key) : ''
    if (val) {
      el.textContent = val
    }
  })

  document.querySelectorAll('[data-i18n-attr]').forEach((el) => {
    const spec = el.getAttribute('data-i18n-attr') || ''
    for (const pair of spec.split(',')) {
      const [attr, key] = pair.split(':').map((s) => s.trim())
      const val = attr && key ? t(key) : ''
      if (val) {
        el.setAttribute(attr, val)
      }
    }
  })
}

async function switchLocale(rawCode, selectEl) {
  const availableCodes = manifestData.locales.map((l) => l.code)
  const fallbackCode = manifestData.defaultLocale || 'es'
  const code = normalizeCode(rawCode, availableCodes, fallbackCode)

  const [fallbackDict, targetDict] = await Promise.all([
    loadDictionary(fallbackCode).catch(() => null),
    loadDictionary(code).catch(() => null),
  ])

  applyTranslations(code, targetDict, fallbackDict)
  if (selectEl) {
    selectEl.value = code
  }
  try {
    window.localStorage.setItem(STORAGE_KEY, code)
  } catch {
    // Ignore storage errors
  }
}

function populateLocaleSelect(selectEl) {
  while (selectEl.firstChild) {
    selectEl.removeChild(selectEl.firstChild)
  }
  for (const loc of manifestData.locales) {
    const opt = document.createElement('option')
    opt.value = loc.code
    opt.textContent = loc.nativeName
    selectEl.appendChild(opt)
  }
}

function inferRepoUrlFromLocation() {
  const { hostname, pathname } = window.location
  if (!hostname.endsWith('.github.io')) return ''
  const owner = hostname.split('.')[0]
  const segments = pathname.split('/').filter(Boolean)
  if (!owner || segments.length === 0) return ''
  return `https://github.com/${owner}/${segments[0]}`
}

async function hydrateVersionMetadata() {
  try {
    const info = await fetchJson('version.json')
    const versionBadge = document.getElementById('site-version-badge')
    const footerMeta = document.getElementById('footer-version-meta')
    const downloadLink = document.getElementById('download-release-link')
    const repoLink = document.getElementById('github-repo-link')

    const label = info.commit && info.version && !String(info.version).includes(info.commit)
      ? `${info.version} (${info.commit})`
      : info.version || 'v0.0.0-dev'

    if (versionBadge) versionBadge.textContent = label
    if (footerMeta) footerMeta.textContent = info.builtAt ? `${label} · ${info.builtAt}` : label

    const repoUrl = info.repoUrl || inferRepoUrlFromLocation()
    const releaseUrl = info.releaseUrl || (repoUrl ? `${repoUrl}/releases/latest` : '')

    if (repoLink && repoUrl) {
      repoLink.setAttribute('href', repoUrl)
      repoLink.setAttribute('rel', 'noopener noreferrer')
    }
    if (downloadLink && releaseUrl) {
      downloadLink.setAttribute('href', releaseUrl)
      downloadLink.setAttribute('rel', 'noopener noreferrer')
    }
  } catch {
    // Keep checked-in defaults when version.json is unavailable
  }
}

async function init() {
  const selectEl = document.getElementById('locale-select')
  try {
    manifestData = await fetchJson('i18n/locales.json')
  } catch {
    // Keep built-in defaults
  }

  if (selectEl) {
    populateLocaleSelect(selectEl)
    selectEl.addEventListener('change', (ev) => {
      const target = ev.target
      if (target && 'value' in target) {
        void switchLocale(target.value, selectEl)
      }
    })
  }

  const initial = detectInitialLocale()
  await switchLocale(initial, selectEl)
  await hydrateVersionMetadata()
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', () => {
    void init()
  })
} else {
  void init()
}
