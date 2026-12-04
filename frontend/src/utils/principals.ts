import type { MessageKey } from '../i18n/locales/es'

const PRINCIPAL_TYPE_KEYS: Record<string, MessageKey> = {
  SQL_LOGIN: 'permissions.typeSqlLogin',
  WINDOWS_LOGIN: 'permissions.typeWindowsLogin',
  WINDOWS_GROUP: 'permissions.typeWindowsGroup',
  SQL_USER: 'permissions.typeSqlUser',
  WINDOWS_USER: 'permissions.typeWindowsUser',
  SERVER_ROLE: 'permissions.typeServerRole',
  DATABASE_ROLE: 'permissions.typeDatabaseRole',
  APPLICATION_ROLE: 'permissions.typeAppRole',
  LOGIN_ROLE: 'permissions.typeLoginRole',
  GROUP_ROLE: 'permissions.typeGroupRole',
  PSEUDO_ROLE: 'permissions.typePseudoRole',
  EXTERNAL_LOGIN: 'permissions.typeExternal',
  EXTERNAL_USER: 'permissions.typeExternal',
  EXTERNAL_GROUP: 'permissions.typeExternal',
  CERTIFICATE_MAPPED_LOGIN: 'permissions.typeCertificate',
  ASYMMETRIC_KEY_MAPPED_LOGIN: 'permissions.typeCertificate',
}

/** Format a scanned DB/server principal_type string into a localized human label. */
export function formatPrincipalType(
  rawType: string,
  t: (key: MessageKey) => string
): string {
  const norm = (rawType || '').trim().toUpperCase()
  const key = PRINCIPAL_TYPE_KEYS[norm]
  if (key) return t(key)
  return rawType ? rawType.replace(/_/g, ' ') : '—'
}
