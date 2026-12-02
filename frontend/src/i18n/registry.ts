import { es, type MessageKey } from './locales/es'
import { en } from './locales/en'

export interface LocaleDefinition {
  code: string
  nativeName: string
  englishName: string
  messages: Partial<Record<MessageKey, string>>
}

const localeMap = new Map<string, LocaleDefinition>()

function registerBuiltins(): void {
  localeMap.clear()
  localeMap.set('es', {
    code: 'es',
    nativeName: 'Español',
    englishName: 'Spanish',
    messages: es,
  })
  localeMap.set('en', {
    code: 'en',
    nativeName: 'English',
    englishName: 'English',
    messages: en,
  })
}

registerBuiltins()

export function registerLocale(def: LocaleDefinition): void {
  const code = def.code.trim().toLowerCase().replace(/_/g, '-')
  if (!code) {
    throw new Error('Locale code must be non-empty')
  }
  localeMap.set(code, { ...def, code })
}

export function getLocaleDefinition(code: string): LocaleDefinition | undefined {
  return localeMap.get(code)
}

export function listRegisteredLocales(): LocaleDefinition[] {
  return Array.from(localeMap.values())
}

export function resetRegisteredLocales(): void {
  registerBuiltins()
}
