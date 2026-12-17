import type { EdgeMouseEvent } from '@vue-flow/core'
import { reactive, type Ref } from 'vue'
import type { ContextMenuSection } from '../components/MapContextMenu.vue'
import type { ServerOption } from '../components/ManualLinkModal.vue'
import type { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import type { AssetApplicationLink, CatalogBookmarkRecord, GraphEdge, GraphNode } from '../types/api'

type TranslateFn = ReturnType<typeof useI18n>['t']
import { extractServerDatabases, type FlowEdgeData, type LayoutDirection } from '../utils/graphLayout'
import { enrichAndSortMapDatabases } from '../utils/mapDbDisplay'
import {
  buildEdgeContextMenuSections,
  buildNodeContextMenuSections,
  buildPaneContextMenuSections,
} from '../utils/mapContextActions'

interface UseMapContextMenuOptions {
  t: TranslateFn
  level: Ref<1 | 2 | 3>
  direction: Ref<LayoutDirection>
  selectedNode: Ref<GraphNode | null>
  selectedObjectIds: Ref<string[]>
  knownServers: Ref<ServerOption[]>
  bookmarks?: Ref<CatalogBookmarkRecord[]>
  assetAppLinks?: Ref<AssetApplicationLink[]>
  nodeLabelsById: Ref<Record<string, string>>
  findDbName: (dbId: string) => string
  drillToDatabase: (dbId: string, dbName?: string) => void
  drillToER: (objectId: string, label?: string) => void
  onQuickPeek?: (node: GraphNode) => void
  openCascadeForObject?: (objectId: string, label: string, databaseId: string, databaseName: string) => void
  removeERFocusObject: (id: string) => void
  goLevel1: () => void
  switchToLevel: (target: 1 | 2 | 3) => void
  focusAndCenterNode: (node: GraphNode) => void
  clearFocus: () => void
  openManualLinkModal: (node: GraphNode) => void
  selectGraphEdge: (edge: GraphEdge) => void
  requestDeleteManualLink: (id: string) => void
  addBasketItem: (kind: 'server' | 'database' | 'object' | 'routine' | 'link', id: string, label: string) => void
  copyToClipboard: (text: string) => Promise<void>
  fitView: () => void
  refreshGraph: () => void
}

export function useMapContextMenu(opts: UseMapContextMenuOptions) {
  const appStore = useAppStore()
  const serversStore = useServersStore()
  const ctxMenu = reactive<{
    open: boolean
    x: number
    y: number
    title: string
    subtitle: string
    targetNodeId: string | null
    sections: ContextMenuSection[]
  }>({ open: false, x: 0, y: 0, title: '', subtitle: '', targetNodeId: null, sections: [] })

  function closeContextMenu(): void {
    ctxMenu.open = false
    ctxMenu.targetNodeId = null
  }

  function openNodeContextMenuAt(x: number, y: number, node: GraphNode): void {
    ctxMenu.x = x
    ctxMenu.y = y
    ctxMenu.title = node.label
    ctxMenu.subtitle = node.engine ? `${node.type} · ${node.engine}` : node.type
    ctxMenu.targetNodeId = node.id
    ctxMenu.sections = buildNodeContextMenuSections(node, {
      t: opts.t,
      level: opts.level.value,
      selectedNodeId: opts.selectedNode.value?.id ?? null,
      selectedObjectIds: opts.selectedObjectIds.value,
      serverDatabases: enrichAndSortMapDatabases(
        node.id,
        extractServerDatabases(node),
        opts.bookmarks?.value ?? [],
        opts.assetAppLinks?.value ?? [],
        serversStore.databaseNotes,
        opts.t
      ),
      resolveDbName: opts.findDbName,
      onDrillDb: opts.drillToDatabase,
      onDrillEr: opts.drillToER,
      onQuickPeek: opts.onQuickPeek,
      onOpenCascade: opts.openCascadeForObject,
      onRemoveFromEr: opts.removeERFocusObject,
      onGoLevel1: opts.goLevel1,
      onSwitchLevel3: () => opts.switchToLevel(3),
      onFocusNode: opts.focusAndCenterNode,
      onClearFocus: opts.clearFocus,
      onOpenManualLink: opts.openManualLinkModal,
      onAddServerBasket: (id, lbl) => opts.addBasketItem('server', id, lbl),
      onAddDatabaseBasket: (id, lbl) => opts.addBasketItem('database', id, lbl),
      onAddObjectBasket: (id, lbl) => opts.addBasketItem('object', id, lbl),
      onAddRoutineBasket: (id, lbl) => opts.addBasketItem('routine', id, lbl),
      onAddLinkBasket: (id, lbl) => opts.addBasketItem('link', id, lbl),
      onOpenLogbook: (targetNode) => {
        const kind = (targetNode.type || '').toLowerCase()
        if (kind === 'server') {
          appStore.openInLogbook({ kind: 'server', serverId: targetNode.id })
          return
        }
        if (kind === 'database') {
          const srvId =
            (typeof targetNode.data?.server_id === 'string' && targetNode.data.server_id) ||
            opts.knownServers.value.find((s) => s.databases.some((d) => d.id === targetNode.id))?.id ||
            ''
          if (srvId) appStore.openInLogbook({ kind: 'database', serverId: srvId, databaseId: targetNode.id })
          return
        }
        const dbId = typeof targetNode.data?.database_id === 'string' ? targetNode.data.database_id : ''
        const srvId =
          (typeof targetNode.data?.server_id === 'string' && targetNode.data.server_id) ||
          opts.knownServers.value.find((s) => s.databases.some((d) => d.id === dbId))?.id ||
          ''
        const objId = (typeof targetNode.data?.object_id === 'string' && targetNode.data.object_id) || targetNode.id
        if (srvId && dbId && objId) {
          appStore.openInLogbook({ kind: 'object', serverId: srvId, databaseId: dbId, objectId: objId })
        }
      },
      onCopyText: (txt) => void opts.copyToClipboard(txt),
    })
    ctxMenu.open = true
  }

  function openNodeContextMenuFromButton(event: MouseEvent, node: GraphNode): void {
    const rect = (event.currentTarget as HTMLElement | null)?.getBoundingClientRect()
    openNodeContextMenuAt(rect ? rect.left : event.clientX, rect ? rect.bottom + 4 : event.clientY, node)
  }

  function onVueFlowEdgeContextMenu(evt: EdgeMouseEvent): void {
    evt.event.preventDefault?.()
    const gEdge = (evt.edge?.data as FlowEdgeData | undefined)?.edge
    if (!gEdge) return
    ctxMenu.x = 'clientX' in evt.event ? evt.event.clientX : 240
    ctxMenu.y = 'clientY' in evt.event ? evt.event.clientY : 200
    ctxMenu.title = gEdge.label || gEdge.id
    ctxMenu.subtitle = `${gEdge.provenance} · ${opts.nodeLabelsById.value[gEdge.source] || gEdge.source} → ${opts.nodeLabelsById.value[gEdge.target] || gEdge.target}`
    ctxMenu.targetNodeId = null
    ctxMenu.sections = buildEdgeContextMenuSections(gEdge, {
      t: opts.t,
      onInspectEdge: opts.selectGraphEdge,
      onAddLinkBasket: (id, lbl) => opts.addBasketItem('link', id, lbl),
      onDeleteManualLink: (id) => opts.requestDeleteManualLink(id),
      onCopyText: (txt) => void opts.copyToClipboard(txt),
    })
    ctxMenu.open = true
  }

  function onVueFlowPaneContextMenu(event: MouseEvent): void {
    event.preventDefault()
    ctxMenu.x = event.clientX
    ctxMenu.y = event.clientY
    ctxMenu.title = opts.t('map.title')
    ctxMenu.subtitle = opts.t(`map.level${opts.level.value}Btn`)
    ctxMenu.targetNodeId = null
    ctxMenu.sections = buildPaneContextMenuSections({
      t: opts.t,
      level: opts.level.value,
      hasFocus: Boolean(opts.selectedNode.value),
      servers: opts.knownServers.value,
      onSwitchLevel: opts.switchToLevel,
      onFitView: opts.fitView,
      onToggleDirection: () => {
        opts.direction.value = opts.direction.value === 'LR' ? 'TB' : 'LR'
      },
      onRefreshGraph: opts.refreshGraph,
      onClearFocus: opts.clearFocus,
    })
    ctxMenu.open = true
  }

  return {
    ctxMenu,
    closeContextMenu,
    openNodeContextMenuAt,
    openNodeContextMenuFromButton,
    onVueFlowEdgeContextMenu,
    onVueFlowPaneContextMenu,
  }
}
