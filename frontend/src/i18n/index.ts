import { computed, ref } from 'vue'
import { es, type MessageKey } from './locales/es'
import {
  getLocaleDefinition,
  listRegisteredLocales,
  registerLocale,
  resetRegisteredLocales,
  type LocaleDefinition,
} from './registry'

const STORAGE_KEY = 'tejonmap.locale'
const DEFAULT_LOCALE = 'es'

function readStoredLocale(): string {
  if (typeof window === 'undefined') return DEFAULT_LOCALE
  try {
    return window.localStorage.getItem(STORAGE_KEY) || DEFAULT_LOCALE
  } catch {
    return DEFAULT_LOCALE
  }
}

export function normalizeLocale(raw?: string | null): string {
  const cleaned = (raw ?? '').trim().toLowerCase().replace(/_/g, '-')
  if (!cleaned) return DEFAULT_LOCALE
  if (getLocaleDefinition(cleaned)) return cleaned
  const base = cleaned.split('-')[0]
  if (base && getLocaleDefinition(base)) return base
  return DEFAULT_LOCALE
}

const activeLocale = ref<string>(normalizeLocale(readStoredLocale()))
const registryRevision = ref(0)

function syncDocumentMeta(code: string): void {
  if (typeof document === 'undefined') return
  document.documentElement.lang = code
  const title = translateForLocale(code, 'app.title')
  if (title) {
    document.title = title
  }
}

function translateForLocale(
  code: string,
  key: MessageKey,
  params?: Record<string, string | number>
): string {
  const def = getLocaleDefinition(code)
  const baseCode = code.includes('-') ? code.split('-')[0] : ''
  const baseDef = baseCode ? getLocaleDefinition(baseCode) : undefined
  let template: string =
    def?.messages[key] ?? baseDef?.messages[key] ?? es[key] ?? String(key)

  if (params) {
    for (const [paramKey, paramValue] of Object.entries(params)) {
      template = template.replaceAll(`{${paramKey}}`, String(paramValue))
    }
  }
  return template
}

export function t(key: MessageKey, params?: Record<string, string | number>): string {
  return translateForLocale(activeLocale.value, key, params)
}

export function setLocale(raw: string): string {
  const next = normalizeLocale(raw)
  activeLocale.value = next
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // Ignore storage failures in restricted contexts
    }
  }
  syncDocumentMeta(next)
  return next
}

export function addLocale(def: LocaleDefinition): void {
  registerLocale(def)
  registryRevision.value++
}

export const availableLocales = computed(() => {
  void registryRevision.value
  return listRegisteredLocales()
})

export function useI18n() {
  return {
    locale: activeLocale,
    availableLocales,
    setLocale,
    t,
  }
}

export function resetI18nForTests(): void {
  resetRegisteredLocales()
  registryRevision.value++
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.removeItem(STORAGE_KEY)
    } catch {
      // ignore
    }
  }
  activeLocale.value = DEFAULT_LOCALE
  syncDocumentMeta(DEFAULT_LOCALE)
}

export type { MessageKey, LocaleDefinition }
