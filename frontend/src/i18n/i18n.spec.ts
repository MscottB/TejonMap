import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '../App.vue'
import {
  addLocale,
  availableLocales,
  normalizeLocale,
  resetI18nForTests,
  setLocale,
  t,
  type MessageKey,
} from './index'
import { en } from './locales/en'
import { es } from './locales/es'
import { resetApiOverride, setApiOverride } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function extractPlaceholders(text: string): string[] {
  const matches = text.match(/\{[a-zA-Z0-9_]+\}/g) ?? []
  return [...new Set(matches)].sort()
}

describe('i18n architecture and desktop UI switching', () => {
  beforeEach(() => {
    resetI18nForTests()
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
    resetI18nForTests()
  })

  it('maintains 100% key and placeholder parity between es and en locales', () => {
    const esKeys = Object.keys(es).sort()
    const enKeys = Object.keys(en).sort()
    expect(enKeys).toEqual(esKeys)

    for (const key of esKeys as MessageKey[]) {
      expect(es[key].trim().length, `empty es key ${key}`).toBeGreaterThan(0)
      expect(en[key].trim().length, `empty en key ${key}`).toBeGreaterThan(0)
      expect(
        extractPlaceholders(en[key]),
        `placeholder mismatch for key ${key}`
      ).toEqual(extractPlaceholders(es[key]))
    }
  })

  it('switches locale, updates document lang/title, persists storage, and interpolates params', () => {
    const store = new Map<string, string>()
    const prevStorage = Object.getOwnPropertyDescriptor(window, 'localStorage')
    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      value: {
        getItem: (k: string) => store.get(k) ?? null,
        setItem: (k: string, v: string) => store.set(k, v),
        removeItem: (k: string) => store.delete(k),
      },
    })
    try {
      expect(normalizeLocale('en-US')).toBe('en')
      expect(normalizeLocale('unknown_XX')).toBe('es')

      const applied = setLocale('en-GB')
      expect(applied).toBe('en')
      expect(document.documentElement.lang).toBe('en')
      expect(document.title).toContain('Read-Only DB Discovery')
      expect(window.localStorage.getItem('tejonmap.locale')).toBe('en')
      expect(t('nav.servers')).toBe('Servers & Security')
      expect(t('mapInspector.stats', { level: 2, nodes: 5, edges: 4 })).toBe(
        'Level 2 · 5 nodes · 4 edges'
      )
    } finally {
      if (prevStorage) {
        Object.defineProperty(window, 'localStorage', prevStorage)
      }
    }
  })

  it('supports registering future locales dynamically with automatic fallback to es', () => {
    addLocale({
      code: 'pt',
      nativeName: 'Português',
      englishName: 'Portuguese',
      messages: {
        'nav.servers': 'Servidores e Segurança',
      },
    })

    expect(availableLocales.value.map((l) => l.code)).toContain('pt')
    expect(setLocale('pt-BR')).toBe('pt')
    expect(t('nav.servers')).toBe('Servidores e Segurança')
    // Untranslated keys fall back cleanly to Spanish master dictionary
    expect(t('nav.explorer')).toBe('Explorador')
  })

  it('updates live UI text and calls backend SetLocale when switching language in App shell', async () => {
    const mock = createFallbackMockApi()
    const setLocaleSpy = vi.fn(async (code: string) => (code.startsWith('en') ? 'en' : 'es'))
    mock.setLocale = setLocaleSpy
    setApiOverride(mock)

    const wrapper = mount(App)
    await flushPromises()

    expect(wrapper.find('[data-testid="nav-servers"]').text()).toContain('Servidores & Seguridad')

    const selector = wrapper.find('[data-testid="locale-selector"]')
    expect(selector.exists()).toBe(true)
    await selector.setValue('en')
    await flushPromises()

    expect(setLocaleSpy).toHaveBeenCalledWith('en')
    expect(wrapper.find('[data-testid="nav-servers"]').text()).toContain('Servers & Security')
    expect(wrapper.find('[data-testid="readonly-shield-indicator"]').text()).toContain(
      'Read-Only Shield: ACTIVE'
    )
    wrapper.unmount()
  })
})
