import { ref, type Ref } from 'vue'
import { api, type GraphPayload, type SearchObjectHit } from '../types/api'

interface UseErFocusOptions {
  level: Ref<1 | 2 | 3>
  focusId: Ref<string>
  focusLabel: Ref<string>
  selectedNode: Ref<unknown>
  selectedEdge: Ref<unknown>
  selectedObjectIds: Ref<string[]>
  selectedObjectLabels: Ref<Record<string, string>>
  payload: Ref<GraphPayload>
  findDbName: (dbId: string) => string
  loadGraph: () => Promise<void>
  closeContextMenu: () => void
  onError: (msg: string) => void
  onAddErBasket: (ids: string[], labelMap: Record<string, string>) => void
  direction: Ref<'LR' | 'TB'>
}

export function useErFocus(opts: UseErFocusOptions) {
  const erSearchQuery = ref('')
  const erSearchHits = ref<SearchObjectHit[]>([])
  let erSearchSeq = 0

  async function searchERObjects(): Promise<void> {
    const seq = ++erSearchSeq
    const q = erSearchQuery.value.trim()
    if (!q) {
      erSearchHits.value = []
      return
    }
    try {
      const res = await api.searchCatalog(q)
      if (seq === erSearchSeq) erSearchHits.value = res.objects ?? []
    } catch (err) {
      if (seq === erSearchSeq) opts.onError(err instanceof Error ? err.message : String(err))
    }
  }

  function selectErTableItem(id: string, databaseId: string, label: string, dbName: string): void {
    opts.selectedObjectLabels.value = { ...opts.selectedObjectLabels.value, [id]: label }
    if (opts.selectedObjectIds.value.includes(id)) return
    if (opts.selectedObjectIds.value.length === 0) {
      opts.focusId.value = databaseId
      opts.focusLabel.value = dbName
    } else if (opts.focusId.value && databaseId !== opts.focusId.value) {
      opts.focusId.value = ''
      opts.focusLabel.value = ''
    }
    opts.selectedObjectIds.value = [...opts.selectedObjectIds.value, id]
    void opts.loadGraph()
  }

  function addERFocusObjectsBatch(items: Array<{ id: string; database_id: string; label: string }>): number {
    if (items.length === 0) return 0
    const existing = new Set(opts.selectedObjectIds.value)
    const nextIds = [...opts.selectedObjectIds.value]
    const nextLabels = { ...opts.selectedObjectLabels.value }
    let added = 0

    for (const item of items) {
      if (!item.id) continue
      nextLabels[item.id] = item.label
      if (existing.has(item.id)) continue
      if (nextIds.length === 0 && item.database_id) {
        opts.focusId.value = item.database_id
        opts.focusLabel.value = opts.findDbName(item.database_id) || opts.focusLabel.value
      } else if (opts.focusId.value && item.database_id && item.database_id !== opts.focusId.value) {
        opts.focusId.value = ''
        opts.focusLabel.value = ''
      }
      existing.add(item.id)
      nextIds.push(item.id)
      added += 1
    }

    opts.selectedObjectLabels.value = nextLabels
    if (added > 0) {
      opts.selectedObjectIds.value = nextIds
      void opts.loadGraph()
    }
    return added
  }

  function addERFocusObject(hit: SearchObjectHit): void {
    const label = hit.schema_name ? `${hit.schema_name}.${hit.name}` : hit.name
    selectErTableItem(hit.id, hit.database_id, label, hit.database_name)
  }

  function toggleERObject(obj: { id: string; database_id: string; label: string }): void {
    if (opts.selectedObjectIds.value.includes(obj.id)) {
      removeERFocusObject(obj.id)
      return
    }
    selectErTableItem(
      obj.id,
      obj.database_id,
      obj.label,
      opts.findDbName(obj.database_id) || opts.focusLabel.value
    )
  }

  function removeERFocusObject(id: string): void {
    opts.selectedObjectIds.value = opts.selectedObjectIds.value.filter((item) => item !== id)
    void opts.loadGraph()
  }

  function clearERFocusObjects(): void {
    opts.selectedObjectIds.value = []
    void opts.loadGraph()
  }

  function drillToER(objectId: string, label?: string): void {
    if (!objectId) return
    opts.closeContextMenu()
    if (label) {
      opts.selectedObjectLabels.value = { ...opts.selectedObjectLabels.value, [objectId]: label }
    }
    if (!opts.selectedObjectIds.value.includes(objectId)) {
      opts.selectedObjectIds.value = [...opts.selectedObjectIds.value, objectId]
    }
    opts.level.value = 3
    opts.direction.value = 'TB'
    opts.selectedNode.value = null
    opts.selectedEdge.value = null
    void opts.loadGraph()
  }

  function addVisibleERToBasket(): void {
    const ids = opts.payload.value.nodes.map((n) => n.id)
    const labelMap = Object.fromEntries(opts.payload.value.nodes.map((n) => [n.id, n.label]))
    opts.onAddErBasket(ids, labelMap)
  }

  return {
    erSearchQuery,
    erSearchHits,
    searchERObjects,
    addERFocusObject,
    addERFocusObjectsBatch,
    toggleERObject,
    removeERFocusObject,
    clearERFocusObjects,
    drillToER,
    addVisibleERToBasket,
  }
}
