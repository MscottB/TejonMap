import { ref } from 'vue'

const STORAGE_KEY = 'tejonmap.discardedDbs'

function normalizeKey(serverId: string, dbName: string): string {
  return `${serverId.trim()}|${dbName.trim().toLowerCase()}`
}

function loadFromStorage(): Set<string> {
  if (typeof window === 'undefined' || !window.localStorage) return new Set()
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return new Set()
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return new Set()
    return new Set(parsed.filter((item): item is string => typeof item === 'string' && item.trim() !== ''))
  } catch {
    return new Set()
  }
}

function persist(set: Set<string>): void {
  if (typeof window === 'undefined' || !window.localStorage) return
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify([...set]))
  } catch {
    // Ignore quota/storage errors in restricted environments
  }
}

const discardedSet = ref<Set<string>>(loadFromStorage())

export function useDiscardedDbs() {
  function isDiscarded(serverId: string, dbName: string): boolean {
    if (!serverId || !dbName) return false
    return discardedSet.value.has(normalizeKey(serverId, dbName))
  }

  function toggleDiscarded(serverId: string, dbName: string): boolean {
    if (!serverId || !dbName) return false
    const key = normalizeKey(serverId, dbName)
    const next = new Set(discardedSet.value)
    const nowDiscarded = !next.has(key)
    if (nowDiscarded) {
      next.add(key)
    } else {
      next.delete(key)
    }
    discardedSet.value = next
    persist(next)
    return nowDiscarded
  }

  function reloadDiscarded(): void {
    discardedSet.value = loadFromStorage()
  }

  function clearAllDiscarded(): void {
    discardedSet.value = new Set()
    persist(discardedSet.value)
  }

  return {
    discardedSet,
    isDiscarded,
    toggleDiscarded,
    reloadDiscarded,
    clearAllDiscarded,
  }
}
