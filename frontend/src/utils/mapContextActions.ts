import type { ContextMenuSection } from '../components/MapContextMenu.vue'
import type { ServerOption } from '../components/ManualLinkModal.vue'
import type { MessageKey } from '../i18n/locales/es'
import type { GraphEdge, GraphNode } from '../types/api'

type TranslateFn = (key: MessageKey, params?: Record<string, string | number>) => string

export interface ServerDatabaseMenuItem {
  id: string
  name: string
  sizeLabel?: string
  appSuffix?: string
  statusLabel?: string
  statusBadgeClass?: string
  markerDotClass?: string
  markerLabel?: string
  hasNote?: boolean
  notePreview?: string
  searchText?: string
  tooltip?: string
}

export interface NodeMenuCallbacks {
  t: TranslateFn
  level: 1 | 2 | 3
  selectedNodeId: string | null
  selectedObjectIds: string[]
  serverDatabases: ServerDatabaseMenuItem[]
  resolveDbName?: (dbId: string) => string
  onDrillDb: (dbId: string, dbName: string) => void
  onDrillEr: (objectId: string, label?: string) => void
  onQuickPeek?: (node: GraphNode) => void
  onOpenCascade?: (objectId: string, label: string, databaseId: string, databaseName: string) => void
  onRemoveFromEr: (objectId: string) => void
  onGoLevel1: () => void
  onSwitchLevel3: () => void
  onFocusNode: (node: GraphNode) => void
  onClearFocus: () => void
  onOpenManualLink: (node: GraphNode) => void
  onAddServerBasket: (id: string, label: string) => void
  onAddDatabaseBasket: (id: string, label: string) => void
  onAddObjectBasket: (id: string, label: string) => void
  onAddRoutineBasket: (id: string, label: string) => void
  onAddLinkBasket: (id: string, label: string) => void
  onOpenLogbook?: (node: GraphNode) => void
  onCopyText: (text: string) => void
}

function getStr(data: Record<string, unknown> | undefined, key: string): string {
  const val = data?.[key]
  return typeof val === 'string' ? val : ''
}

export function buildNodeContextMenuSections(
  node: GraphNode,
  cb: NodeMenuCallbacks
): ContextMenuSection[] {
  const sections: ContextMenuSection[] = []
  const nodeType = (node.type || '').toLowerCase()
  const objectId = getStr(node.data, 'object_id') || node.id
  const routineId = getStr(node.data, 'routine_id')
  const dbId = getStr(node.data, 'database_id') || getStr(node.data, 'resolved_database_id')
  const isTableLike =
    Boolean(getStr(node.data, 'object_id')) ||
    nodeType === 'table' ||
    nodeType === 'view' ||
    nodeType === 'foreign_table' ||
    nodeType === 'synonym'

  if (nodeType === 'server') {
    const dbItems =
      cb.serverDatabases.length > 0
        ? cb.serverDatabases.map((db) => ({
            id: `db-${db.id}`,
            label: db.name,
            sublabel: db.sizeLabel ? `${db.sizeLabel} · ${cb.t('mapMenu.level2Arrow')}` : cb.t('mapMenu.level2Arrow'),
            appSuffix: db.appSuffix,
            badgeLabel: db.statusLabel,
            badgeClass: db.statusBadgeClass,
            markerDotClass: db.markerDotClass,
            markerTitle: db.markerLabel,
            hasNote: db.hasNote,
            noteTitle: db.notePreview,
            searchText: db.searchText,
            title: db.tooltip || db.name,
            tone: 'primary' as const,
            onSelect: () => cb.onDrillDb(db.id, db.name),
          }))
        : [
            {
              id: 'no-dbs',
              label: cb.t('mapMenu.noDatabases'),
              disabled: true,
              onSelect: () => {},
            },
          ]
    sections.push({
      title: cb.t('mapMenu.databasesSection'),
      scrollable: cb.serverDatabases.length > 5,
      items: dbItems,
    })
  } else if (nodeType === 'database') {
    sections.push({
      items: [
        {
          id: 'go-level3',
          label: cb.t('mapMenu.goLevel3'),
          tone: 'primary',
          onSelect: cb.onSwitchLevel3,
        },
        {
          id: 'go-level1',
          label: cb.t('mapMenu.goLevel1'),
          onSelect: cb.onGoLevel1,
        },
      ],
    })
  } else if (isTableLike) {
    const navItems = []
    if (cb.onQuickPeek) {
      navItems.push({
        id: 'quick-peek',
        label: cb.t('mapMenu.quickPeekTable'),
        tone: 'primary' as const,
        onSelect: () => cb.onQuickPeek?.(node),
      })
    }
    if (cb.level === 3) {
      navItems.push({
        id: 'expand-er',
        label: cb.t('mapMenu.expandErNeighbors'),
        tone: 'primary' as const,
        onSelect: () => cb.onDrillEr(objectId, node.label),
      })
      if (cb.selectedObjectIds.includes(objectId)) {
        navItems.push({
          id: 'remove-er',
          label: cb.t('mapMenu.removeFromEr'),
          tone: 'danger' as const,
          onSelect: () => cb.onRemoveFromEr(objectId),
        })
      }
      if (dbId) {
        const resolvedDbName = getStr(node.data, 'database_name') || cb.resolveDbName?.(dbId) || ''
        navItems.push({
          id: 'open-db-level2',
          label: cb.t('mapMenu.openDbLevel2'),
          onSelect: () => cb.onDrillDb(dbId, resolvedDbName),
        })
      }
    } else {
      navItems.push({
        id: 'open-er',
        label: cb.t('mapMenu.openEr'),
        tone: 'primary' as const,
        onSelect: () => cb.onDrillEr(objectId, node.label),
      })
    }
    if (cb.onOpenCascade) {
      const resolvedDbName = getStr(node.data, 'database_name') || (dbId ? cb.resolveDbName?.(dbId) || '' : '')
      navItems.push({
        id: 'open-cascade',
        label: cb.t('mapMenu.openCascade'),
        onSelect: () => cb.onOpenCascade?.(objectId, node.label, dbId, resolvedDbName),
      })
    }
    if (cb.level > 1) {
      navItems.push({
        id: 'go-level1',
        label: cb.t('mapMenu.goLevel1'),
        onSelect: cb.onGoLevel1,
      })
    }
    sections.push({ items: navItems })
  } else if (nodeType === 'unmapped') {
    sections.push({
      items: [
        {
          id: 'link-external',
          label: cb.t('mapMenu.linkExternal'),
          tone: 'primary',
          onSelect: () => cb.onOpenManualLink(node),
        },
      ],
    })
  } else if (routineId || dbId || cb.level > 1) {
    const navItems = []
    if (routineId && cb.onQuickPeek) {
      navItems.push({
        id: 'quick-peek',
        label: cb.t('mapMenu.quickPeekRoutine'),
        tone: 'primary' as const,
        onSelect: () => cb.onQuickPeek?.(node),
      })
    }
    if (dbId) {
      const resolvedDbName = getStr(node.data, 'database_name') || cb.resolveDbName?.(dbId) || ''
      navItems.push({
        id: 'open-db-level2',
        label: cb.t('mapMenu.openDbLevel2'),
        tone: 'primary' as const,
        onSelect: () => cb.onDrillDb(dbId, resolvedDbName),
      })
    }
    if (cb.level > 1) {
      navItems.push({
        id: 'go-level1',
        label: cb.t('mapMenu.goLevel1'),
        onSelect: cb.onGoLevel1,
      })
    }
    sections.push({ items: navItems })
  }

  const basketItems = []
  if (nodeType === 'server') {
    basketItems.push({
      id: 'add-server-basket',
      label: cb.t('mapMenu.addServerBasket'),
      onSelect: () => cb.onAddServerBasket(node.id, node.label),
    })
  } else if (nodeType === 'database') {
    basketItems.push({
      id: 'add-db-basket',
      label: cb.t('mapMenu.addDbBasket'),
      onSelect: () => cb.onAddDatabaseBasket(node.id, node.label),
    })
  } else if (isTableLike) {
    basketItems.push({
      id: 'add-object-basket',
      label: cb.t('mapMenu.addObjectBasket'),
      onSelect: () => cb.onAddObjectBasket(objectId, node.label),
    })
  } else if (routineId) {
    basketItems.push({
      id: 'add-routine-basket',
      label: cb.t('mapMenu.addRoutineBasket'),
      onSelect: () => cb.onAddRoutineBasket(routineId, node.label),
    })
  } else if (nodeType === 'unmapped') {
    const linkId = getStr(node.data, 'link_id') || node.id
    basketItems.push({
      id: 'add-link-basket',
      label: cb.t('mapMenu.addLinkBasket'),
      onSelect: () => cb.onAddLinkBasket(linkId, node.label),
    })
  }

  const utilItems = [
    ...basketItems,
    ...(cb.onOpenLogbook && (nodeType === 'server' || nodeType === 'database' || isTableLike)
      ? [
          {
            id: 'open-logbook',
            label: cb.t('mapMenu.openLogbook'),
            onSelect: () => cb.onOpenLogbook?.(node),
          },
        ]
      : []),
    cb.selectedNodeId === node.id
      ? {
          id: 'clear-focus',
          label: cb.t('mapMenu.clearFocus'),
          onSelect: cb.onClearFocus,
        }
      : {
          id: 'focus-neighbors',
          label: cb.t('mapMenu.focusNeighbors'),
          onSelect: () => cb.onFocusNode(node),
        },
    {
      id: 'copy-name',
      label: cb.t('mapMenu.copyName'),
      onSelect: () => cb.onCopyText(node.label),
    },
  ]
  sections.push({ items: utilItems })

  return sections
}

export interface EdgeMenuCallbacks {
  t: TranslateFn
  onInspectEdge: (edge: GraphEdge) => void
  onAddLinkBasket: (id: string, label: string) => void
  onDeleteManualLink: (manualLinkId: string) => void
  onCopyText: (text: string) => void
}

export function buildEdgeContextMenuSections(
  edge: GraphEdge,
  cb: EdgeMenuCallbacks
): ContextMenuSection[] {
  const linkId = getStr(edge.data, 'link_id') || getStr(edge.data, 'manual_link_id') || edge.id
  const manualLinkId = getStr(edge.data, 'manual_link_id')
  const items = [
    {
      id: 'inspect-edge',
      label: cb.t('mapMenu.inspectEdge'),
      tone: 'primary' as const,
      onSelect: () => cb.onInspectEdge(edge),
    },
    ...(linkId
      ? [
          {
            id: 'add-link-basket',
            label: cb.t('mapMenu.addLinkBasket'),
            onSelect: () => cb.onAddLinkBasket(linkId, edge.label || linkId),
          },
        ]
      : []),
    {
      id: 'copy-name',
      label: cb.t('mapMenu.copyName'),
      onSelect: () => cb.onCopyText(edge.label || edge.id),
    },
  ]
  const sections: ContextMenuSection[] = [{ items }]
  if (edge.provenance === 'manual' && manualLinkId) {
    sections.push({
      items: [
        {
          id: 'delete-manual-link',
          label: cb.t('mapMenu.deleteManualLink'),
          tone: 'danger',
          onSelect: () => cb.onDeleteManualLink(manualLinkId),
        },
      ],
    })
  }
  return sections
}

export interface PaneMenuCallbacks {
  t: TranslateFn
  level: 1 | 2 | 3
  hasFocus: boolean
  servers: ServerOption[]
  onSwitchLevel: (lvl: 1 | 2 | 3) => void
  onFitView: () => void
  onToggleDirection: () => void
  onRefreshGraph: () => void
  onClearFocus: () => void
}

export function buildPaneContextMenuSections(cb: PaneMenuCallbacks): ContextMenuSection[] {
  const levelItems = [
    ...(cb.level !== 1
      ? [
          {
            id: 'go-level1',
            label: cb.t('mapMenu.goLevel1'),
            onSelect: () => cb.onSwitchLevel(1),
          },
        ]
      : []),
    ...(cb.level !== 2 && cb.servers.some((s) => s.databases.length > 0)
      ? [
          {
            id: 'go-level2',
            label: cb.t('mapMenu.goLevel2'),
            onSelect: () => cb.onSwitchLevel(2),
          },
        ]
      : []),
    ...(cb.level !== 3
      ? [
          {
            id: 'go-level3',
            label: cb.t('mapMenu.goLevel3'),
            onSelect: () => cb.onSwitchLevel(3),
          },
        ]
      : []),
  ]

  const canvasItems = [
    {
      id: 'fit-view',
      label: cb.t('mapMenu.fitView'),
      tone: 'primary' as const,
      onSelect: cb.onFitView,
    },
    {
      id: 'toggle-direction',
      label: cb.t('mapMenu.toggleDirection'),
      onSelect: cb.onToggleDirection,
    },
    {
      id: 'refresh-graph',
      label: cb.t('mapMenu.refreshGraph'),
      onSelect: cb.onRefreshGraph,
    },
    ...(cb.hasFocus
      ? [
          {
            id: 'clear-focus',
            label: cb.t('mapMenu.clearFocus'),
            onSelect: cb.onClearFocus,
          },
        ]
      : []),
  ]

  return [
    { items: canvasItems },
    ...(levelItems.length > 0 ? [{ items: levelItems }] : []),
  ]
}
