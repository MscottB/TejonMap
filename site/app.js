const STORAGE_LOCALE_KEY = 'tejonmap.site.locale'
const STORAGE_THEME_KEY = 'tejonmap.site.theme'

const dictCache = new Map()
let activeDict = {}
let fallbackDictCache = {}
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
    const fromStorage = window.localStorage.getItem(STORAGE_LOCALE_KEY)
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

function lookupText(key) {
  return (activeDict && activeDict[key]) || (fallbackDictCache && fallbackDictCache[key]) || ''
}

function applyTranslations(code, dict, fallbackDict) {
  activeDict = dict || {}
  fallbackDictCache = fallbackDict || {}

  document.documentElement.lang = code
  const isHelpPage = document.body && document.body.dataset.page === 'help'
  const titleText = lookupText(isHelpPage ? 'help.meta.title' : 'meta.title')
  if (titleText) {
    document.title = titleText
  }
  const metaDesc = document.querySelector('meta[name="description"]')
  const descText = lookupText(isHelpPage ? 'help.meta.description' : 'meta.description')
  if (metaDesc && descText) {
    metaDesc.setAttribute('content', descText)
  }

  document.querySelectorAll('[data-i18n]').forEach((el) => {
    const key = el.getAttribute('data-i18n')
    const val = key ? lookupText(key) : ''
    if (val) {
      el.textContent = val
    }
  })

  document.querySelectorAll('[data-i18n-attr]').forEach((el) => {
    const spec = el.getAttribute('data-i18n-attr') || ''
    for (const pair of spec.split(',')) {
      const [attr, key] = pair.split(':').map((s) => s.trim())
      const val = attr && key ? lookupText(key) : ''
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
    window.localStorage.setItem(STORAGE_LOCALE_KEY, code)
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
    opt.textContent = `${loc.code.toUpperCase()} · ${loc.nativeName}`
    selectEl.appendChild(opt)
  }
}

function initThemeToggle() {
  const btn = document.getElementById('theme-toggle-btn')
  let initial = 'light'
  try {
    const stored = window.localStorage.getItem(STORAGE_THEME_KEY)
    if (stored === 'light' || stored === 'dark') {
      initial = stored
    } else if (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) {
      initial = 'dark'
    }
  } catch {
    // Keep light default
  }

  const applyTheme = (theme) => {
    document.documentElement.setAttribute('data-theme', theme)
    if (btn) {
      btn.setAttribute('aria-pressed', theme === 'dark' ? 'true' : 'false')
    }
  }

  applyTheme(initial)
  if (!btn) return

  btn.addEventListener('click', () => {
    const current = document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark'
    const next = current === 'dark' ? 'light' : 'dark'
    applyTheme(next)
    try {
      window.localStorage.setItem(STORAGE_THEME_KEY, next)
    } catch {
      // Ignore storage errors
    }
  })
}

function initMobileMenu() {
  const btn = document.getElementById('mobile-menu-btn')
  const panel = document.getElementById('mobile-nav-panel')
  if (!btn || !panel) return

  const setOpen = (open) => {
    btn.setAttribute('aria-expanded', open ? 'true' : 'false')
    panel.hidden = !open
  }

  btn.addEventListener('click', () => {
    setOpen(panel.hidden)
  })

  panel.querySelectorAll('a').forEach((link) => {
    link.addEventListener('click', () => setOpen(false))
  })

  document.addEventListener('keydown', (ev) => {
    if (ev.key === 'Escape' && !panel.hidden) {
      setOpen(false)
      btn.focus()
    }
  })
}

function initWindowTabs() {
  const tabs = Array.from(document.querySelectorAll('.window-tab[role="tab"]'))
  if (tabs.length === 0) return

  const activate = (targetTab, moveFocus) => {
    tabs.forEach((tab) => {
      const selected = tab === targetTab
      tab.setAttribute('aria-selected', selected ? 'true' : 'false')
      tab.tabIndex = selected ? 0 : -1
      const panelId = tab.getAttribute('aria-controls')
      if (panelId) {
        const panel = document.getElementById(panelId)
        if (panel) panel.hidden = !selected
      }
    })
    if (moveFocus) targetTab.focus()
  }

  tabs.forEach((tab, idx) => {
    tab.addEventListener('click', () => activate(tab, false))
    tab.addEventListener('keydown', (ev) => {
      if (ev.key === 'ArrowRight') {
        ev.preventDefault()
        activate(tabs[(idx + 1) % tabs.length], true)
      } else if (ev.key === 'ArrowLeft') {
        ev.preventDefault()
        activate(tabs[(idx - 1 + tabs.length) % tabs.length], true)
      } else if (ev.key === 'Home') {
        ev.preventDefault()
        activate(tabs[0], true)
      } else if (ev.key === 'End') {
        ev.preventDefault()
        activate(tabs[tabs.length - 1], true)
      }
    })
  })
}

function initMapLevelSwitcher() {
  const buttons = Array.from(document.querySelectorAll('[data-map-level]'))
  const views = Array.from(document.querySelectorAll('[data-map-view]'))
  if (buttons.length === 0 || views.length === 0) return

  buttons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const target = btn.getAttribute('data-map-level')
      buttons.forEach((b) => {
        b.classList.toggle('is-active', b === btn)
      })
      views.forEach((v) => {
        v.hidden = v.getAttribute('data-map-view') !== target
      })
    })
  })
}

function initCopyButtons() {
  document.querySelectorAll('[data-copy-target]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const targetId = btn.getAttribute('data-copy-target')
      const el = targetId ? document.getElementById(targetId) : null
      if (!el) return
      const text = el.textContent || ''
      try {
        await navigator.clipboard.writeText(text.trim())
        const copiedLabel = lookupText('common.copied') || 'Copiado'
        const defaultLabel = lookupText('common.copy') || 'Copiar'
        btn.textContent = copiedLabel
        window.setTimeout(() => {
          btn.textContent = lookupText('common.copy') || defaultLabel
        }, 1600)
      } catch {
        // Ignore clipboard errors in restricted contexts
      }
    })
  })
}

function initScrollReveal() {
  const reduceMotion =
    window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  if (reduceMotion || typeof window.IntersectionObserver !== 'function') return

  const items = document.querySelectorAll('.reveal')
  if (items.length === 0) return

  document.documentElement.classList.add('js-reveal')
  const observer = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        if (entry.isIntersecting) {
          entry.target.classList.add('is-visible')
          observer.unobserve(entry.target)
        }
      })
    },
    { threshold: 0.08 }
  )
  items.forEach((el) => observer.observe(el))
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
    const headerVer = document.getElementById('header-version-pill')
    const footerMeta = document.getElementById('footer-version-meta')
    const repoLinks = [
      document.getElementById('github-repo-link'),
      document.getElementById('closing-repo-link'),
      document.getElementById('footer-repo-link'),
    ]

    const label =
      info.commit && info.version && !String(info.version).includes(info.commit)
        ? `${info.version}-${info.commit}`
        : info.version || '2.5.4'

    if (versionBadge) versionBadge.textContent = label
    if (headerVer) headerVer.textContent = `v${info.version || '2.5.4'}`
    if (footerMeta) footerMeta.textContent = info.builtAt ? `${label} · ${info.builtAt}` : label

    const repoUrl = info.repoUrl || inferRepoUrlFromLocation()
    const releaseLatestUrl = info.releaseUrl || (repoUrl ? `${repoUrl}/releases/latest` : '')
    const releaseAllUrl = repoUrl ? `${repoUrl}/releases` : ''

    repoLinks.forEach((link) => {
      if (link && repoUrl) {
        link.setAttribute('href', repoUrl)
        link.setAttribute('rel', 'noopener noreferrer')
      }
    })

    document.querySelectorAll('[data-release-href]').forEach((link) => {
      const kind = link.getAttribute('data-release-href')
      const href = kind === 'all' ? releaseAllUrl : releaseLatestUrl
      if (href) {
        link.setAttribute('href', href)
        link.setAttribute('rel', 'noopener noreferrer')
      }
    })
  } catch {
    // Keep checked-in defaults when version.json is unavailable
  }
}

function normalizeHelpText(value) {
  return String(value || '')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
}

function initHelpSearch() {
  const input = document.getElementById('help-search-input')
  const clearBtn = document.getElementById('help-search-clear')
  const emptyEl = document.getElementById('help-search-empty')
  const letterBtns = Array.from(document.querySelectorAll('[data-glossary-letter]'))
  if (!input && letterBtns.length === 0) return

  let activeLetter = 'ALL'

  const applyFilter = () => {
    const raw = input ? input.value.trim() : ''
    const tokens = normalizeHelpText(raw).split(/\s+/).filter(Boolean)
    if (clearBtn) clearBtn.hidden = raw.length === 0

    let visibleCount = 0
    document.querySelectorAll('[data-help-item]').forEach((item) => {
      const letter = item.getAttribute('data-letter')
      const letterOk = !letter || activeLetter === 'ALL' || tokens.length > 0 || letter === activeLetter
      const haystack = normalizeHelpText(item.textContent || '')
      const queryOk = tokens.length === 0 || tokens.every((tok) => haystack.includes(tok))
      const show = letterOk && queryOk
      item.hidden = !show
      if (show) visibleCount += 1
    })

    document.querySelectorAll('[data-help-section]').forEach((section) => {
      const items = Array.from(section.querySelectorAll('[data-help-item]'))
      section.hidden = items.length > 0 && items.every((el) => el.hidden)
    })

    if (emptyEl) {
      emptyEl.hidden = visibleCount > 0
    }
  }

  if (input) {
    input.addEventListener('input', applyFilter)
  }
  if (clearBtn && input) {
    clearBtn.addEventListener('click', () => {
      input.value = ''
      activeLetter = 'ALL'
      letterBtns.forEach((b) => b.classList.toggle('is-active', b.getAttribute('data-glossary-letter') === 'ALL'))
      applyFilter()
      input.focus()
    })
  }

  letterBtns.forEach((btn) => {
    btn.addEventListener('click', () => {
      activeLetter = btn.getAttribute('data-glossary-letter') || 'ALL'
      letterBtns.forEach((b) => b.classList.toggle('is-active', b === btn))
      applyFilter()
    })
  })
}

function initHelpLightbox() {
  const dialog = document.getElementById('help-lightbox')
  const closeBtn = document.getElementById('help-lightbox-close')
  const imgEl = document.getElementById('help-lightbox-img')
  const titleEl = document.getElementById('help-lightbox-title')
  const captionEl = document.getElementById('help-lightbox-caption')
  if (!dialog || !imgEl || typeof dialog.showModal !== 'function') return

  document.querySelectorAll('[data-lightbox-src]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const src = btn.getAttribute('data-lightbox-src') || ''
      const titleKey = btn.getAttribute('data-lightbox-title-key') || ''
      const captionKey = btn.getAttribute('data-lightbox-caption-key') || ''
      const titleText = lookupText(titleKey) || btn.textContent || ''
      const captionText = lookupText(captionKey) || ''

      imgEl.setAttribute('src', src)
      imgEl.setAttribute('alt', captionText || titleText)
      if (titleEl) titleEl.textContent = titleText
      if (captionEl) captionEl.textContent = captionText
      dialog.showModal()
    })
  })

  if (closeBtn) {
    closeBtn.addEventListener('click', () => dialog.close())
  }
  dialog.addEventListener('click', (ev) => {
    if (ev.target === dialog) dialog.close()
  })
}

function initHeroStageSwitcher() {
  const tabs = Array.from(document.querySelectorAll('[data-stage-tab]'))
  const img = document.getElementById('hero-stage-img')
  const zoomBtn = document.getElementById('hero-stage-zoom-btn')
  if (tabs.length === 0 || !img || !zoomBtn) return

  tabs.forEach((tab) => {
    tab.addEventListener('click', () => {
      const src = tab.getAttribute('data-src') || ''
      const titleKey = tab.getAttribute('data-title-key') || ''
      const captionKey = tab.getAttribute('data-caption-key') || ''

      tabs.forEach((t) => {
        const active = t === tab
        t.classList.toggle('is-active', active)
        t.setAttribute('aria-selected', active ? 'true' : 'false')
      })

      if (src) {
        img.setAttribute('src', src)
        zoomBtn.setAttribute('data-lightbox-src', src)
      }
      if (titleKey) {
        zoomBtn.setAttribute('data-lightbox-title-key', titleKey)
      }
      if (captionKey) {
        zoomBtn.setAttribute('data-lightbox-caption-key', captionKey)
        const altText = lookupText(captionKey)
        if (altText) img.setAttribute('alt', altText)
      }
    })
  })
}

function initSpotlightSwitchers() {
  document.querySelectorAll('[data-spotlight-group]').forEach((group) => {
    const buttons = Array.from(group.querySelectorAll('[data-shot-btn]'))
    const img = group.querySelector('[data-spotlight-img]')
    const zoomBtn = group.querySelector('[data-spotlight-zoom]')
    if (buttons.length === 0 || !img || !zoomBtn) return

    buttons.forEach((btn) => {
      btn.addEventListener('click', () => {
        const src = btn.getAttribute('data-src') || ''
        const titleKey = btn.getAttribute('data-title-key') || ''
        const captionKey = btn.getAttribute('data-caption-key') || ''

        buttons.forEach((b) => b.classList.toggle('is-active', b === btn))

        if (src) {
          img.setAttribute('src', src)
          zoomBtn.setAttribute('data-lightbox-src', src)
        }
        if (titleKey) {
          zoomBtn.setAttribute('data-lightbox-title-key', titleKey)
        }
        if (captionKey) {
          zoomBtn.setAttribute('data-lightbox-caption-key', captionKey)
          const altText = lookupText(captionKey)
          if (altText) img.setAttribute('alt', altText)
        }
      })
    })
  })
}

async function init() {
  initThemeToggle()
  initMobileMenu()
  initWindowTabs()
  initMapLevelSwitcher()
  initHeroStageSwitcher()
  initSpotlightSwitchers()
  initCopyButtons()
  initScrollReveal()
  initHelpSearch()
  initHelpLightbox()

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
