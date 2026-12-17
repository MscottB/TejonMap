import type { Edge, Node } from '@vue-flow/core'
import { api, getApi, type CascadeNode, type ColumnRecord, type GraphNode } from '../types/api'
import { formatLocalDateTimeLabel } from './baselines'
import { cascadeNodeDisplayName } from './cascadeGraph'
import type { LayoutDirection } from './graphLayout'

export const MAX_PNG_DIM = 8192
export const MAX_PNG_PIXELS = 48_000_000
export const PNG_LOW_READABILITY_SCALE = 0.75

export interface DiagramLegendItem {
  label: string
  color: string
  dashed?: boolean
}

export interface DiagramExportLabels {
  rootBadge?: string
  dbPrefix?: string
  databasesCount?: (count: number) => string
  moreColumns?: (count: number) => string
}

export interface DiagramExportOptions {
  title: string
  subtitle?: string
  warningBanner?: string
  labels?: DiagramExportLabels
  nodes: Node[]
  edges: Edge[]
  direction: LayoutDirection
  legendItems?: DiagramLegendItem[]
}

export interface DiagramExportResult {
  path: string
  scale: number
  lowReadability: boolean
}

interface RenderNodeBox {
  id: string
  x: number
  y: number
  width: number
  height: number
  badge: string
  titleLines: string[]
  meta: string
  extraLines: string[]
  fill: string
  stroke: string
  badgeBg: string
  badgeText: string
  dashed: boolean
}

function escapeXml(raw: string): string {
  return String(raw ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

export function wrapSvgText(text: string, maxCharsPerLine: number): string[] {
  const s = String(text ?? '').trim()
  if (!s) return ['']
  const limit = Math.max(8, maxCharsPerLine)
  if (s.length <= limit) return [s]
  const lines: string[] = []
  let rest = s
  while (rest.length > limit) {
    let splitAt = -1
    for (let i = limit; i >= Math.max(4, Math.floor(limit * 0.45)); i--) {
      const ch = rest[i - 1]
      if (ch === '.' || ch === '_' || ch === '/' || ch === ' ' || ch === '-') {
        splitAt = i
        break
      }
    }
    if (splitAt <= 0) splitAt = limit
    lines.push(rest.slice(0, splitAt).trimEnd())
    rest = rest.slice(splitAt).trimStart()
  }
  if (rest) lines.push(rest)
  return lines
}

export function computePngExportScale(
  width: number,
  height: number
): { scale: number; pixelWidth: number; pixelHeight: number; lowReadability: boolean } {
  const w = Math.max(1, width)
  const h = Math.max(1, height)
  const maxDim = Math.max(w, h)
  const dimScale = MAX_PNG_DIM / maxDim
  const areaScale = Math.sqrt(MAX_PNG_PIXELS / (w * h))
  const scale = Math.min(2, dimScale, areaScale)
  return {
    scale,
    pixelWidth: Math.max(1, Math.round(w * scale)),
    pixelHeight: Math.max(1, Math.round(h * scale)),
    lowReadability: scale < PNG_LOW_READABILITY_SCALE,
  }
}

function extractRenderBox(n: Node, labels?: DiagramExportLabels): RenderNodeBox {
  const x = Number(n.position?.x ?? 0)
  const y = Number(n.position?.y ?? 0)
  const rawData = (n.data ?? {}) as Record<string, unknown>
  const rootBadgeText = labels?.rootBadge || 'ROOT'
  const dbPrefixText = labels?.dbPrefix || 'DB'
  const dbCountText = labels?.databasesCount ?? ((count: number) => `${count} DB(s)`)
  const moreColsText = labels?.moreColumns ?? ((count: number) => `+${count} col.`)

  // Cascade node
  if (n.type === 'cascade' && rawData.node && typeof rawData.node === 'object') {
    const cn = rawData.node as CascadeNode
    const isRoot = Boolean(rawData.isRoot)
    const isTrigger = (cn.sub_type || '').toUpperCase() === 'TRIGGER'
    const sharedCount = typeof rawData.sharedIncomingCount === 'number' ? rawData.sharedIncomingCount : 0

    let fill = '#ffffff'
    let stroke = '#6ee7b7'
    let badgeBg = '#d1fae5'
    let badgeText = '#065f46'
    let dashed = false

    if (isRoot) {
      fill = '#f8fafc'
      stroke = '#1e293b'
    } else if (cn.kind === 'external') {
      fill = '#f8fafc'
      stroke = '#94a3b8'
      badgeBg = '#e2e8f0'
      badgeText = '#334155'
      dashed = true
    } else if (isTrigger) {
      fill = '#fffbeb'
      stroke = '#f59e0b'
      badgeBg = '#fde68a'
      badgeText = '#78350f'
    } else if (cn.kind === 'routine') {
      fill = '#eef2ff'
      stroke = '#a5b4fc'
      badgeBg = '#e0e7ff'
      badgeText = '#312e81'
    }

    const extra: string[] = []
    if (cn.cross_db && cn.database_name) extra.push(`${dbPrefixText}: ${cn.database_name}`)
    if (cn.trigger_event) extra.push(cn.trigger_event)
    if (sharedCount >= 2) extra.push(`×${sharedCount}`)
    if (cn.applications && cn.applications.length > 0) {
      extra.push(cn.applications.slice(0, 2).map((a) => a.name).join(', '))
    }

    const titleLines = wrapSvgText(cascadeNodeDisplayName(cn), 29)
    const wrappedExtra = extra.slice(0, 3).flatMap((line) => wrapSvgText(line, 36))
    const width = 248
    const height = Math.max(82, 48 + titleLines.length * 14 + wrappedExtra.length * 15)
    return {
      id: n.id,
      x,
      y,
      width,
      height,
      badge: (cn.sub_type || cn.kind || 'NODE').toUpperCase(),
      titleLines,
      meta: isRoot ? rootBadgeText : cn.depth > 0 ? `+${cn.depth}` : `${cn.depth}`,
      extraLines: wrappedExtra,
      fill,
      stroke,
      badgeBg,
      badgeText,
      dashed,
    }
  }

  // Architecture Map node
  const gn = (rawData.node && typeof rawData.node === 'object' ? rawData.node : null) as GraphNode | null
  const nodeType = (gn?.type || n.type || 'node').toLowerCase()
  const label = gn?.label || String(n.label ?? n.id)
  const engine = gn?.engine || ''
  const cols = Array.isArray(gn?.data?.columns) ? (gn!.data.columns as ColumnRecord[]) : []

  let fill = '#ffffff'
  let stroke = '#cbd5e1'
  let badgeBg = '#f1f5f9'
  let badgeText = '#334155'
  let dashed = false

  if (nodeType === 'unmapped') {
    fill = '#fffbeb'
    stroke = '#f59e0b'
    badgeBg = '#fde68a'
    badgeText = '#78350f'
    dashed = true
  } else if (nodeType === 'session_bridge') {
    fill = '#f0f9ff'
    stroke = '#38bdf8'
    badgeBg = '#e0f2fe'
    badgeText = '#075985'
  } else if (nodeType === 'server' || nodeType === 'database') {
    stroke = '#10b981'
    badgeBg = '#d1fae5'
    badgeText = '#065f46'
  }

  const extra: string[] = []
  if (nodeType === 'server' && typeof gn?.data?.database_count === 'number') {
    extra.push(dbCountText(gn.data.database_count))
  }
  if (cols.length > 0) {
    for (const c of cols.slice(0, 6)) {
      extra.push(`${c.is_pk ? '[PK] ' : ''}${c.name}: ${c.data_type || ''}`)
    }
    if (cols.length > 6) extra.push(moreColsText(cols.length - 6))
  }

  const titleLines = wrapSvgText(label, 28)
  const wrappedExtra = extra.flatMap((line) => wrapSvgText(line, 34))
  const width = 240
  const height = Math.max(78, 46 + titleLines.length * 14 + wrappedExtra.length * 15)
  return {
    id: n.id,
    x,
    y,
    width,
    height,
    badge: nodeType.toUpperCase(),
    titleLines,
    meta: engine.toUpperCase(),
    extraLines: wrappedExtra,
    fill,
    stroke,
    badgeBg,
    badgeText,
    dashed,
  }
}

/** Build a standalone, unclipped SVG document from the current laid-out VueFlow graph. */
export function buildDiagramSVG(opts: DiagramExportOptions): { svg: string; width: number; height: number } {
  const boxes = opts.nodes.map((n) => extractRenderBox(n, opts.labels))
  const boxById = new Map<string, RenderNodeBox>(boxes.map((b) => [b.id, b]))

  const PAD = 48
  const HEADER_H = 64
  const warningText = (opts.warningBanner || '').trim()
  const BANNER_H = warningText ? 30 : 0
  const LEGEND_H = opts.legendItems && opts.legendItems.length > 0 ? 42 : 0

  let minX = 0
  let minY = 0
  let maxX = 640
  let maxY = 360

  if (boxes.length > 0) {
    minX = Math.min(...boxes.map((b) => b.x))
    minY = Math.min(...boxes.map((b) => b.y))
    maxX = Math.max(...boxes.map((b) => b.x + b.width))
    maxY = Math.max(...boxes.map((b) => b.y + b.height))
  }

  const contentW = Math.max(480, maxX - minX)
  const contentH = Math.max(240, maxY - minY)
  const totalW = Math.ceil(contentW + PAD * 2)
  const totalH = Math.ceil(HEADER_H + BANNER_H + contentH + PAD * 2 + LEGEND_H)

  const offsetX = PAD - minX
  const offsetY = HEADER_H + BANNER_H + PAD - minY

  const colorMarkers = new Map<string, string>()
  const markerIdFor = (color: string): string => {
    const clean = color || '#64748b'
    let mid = colorMarkers.get(clean)
    if (!mid) {
      mid = `arrow-${colorMarkers.size}`
      colorMarkers.set(clean, mid)
    }
    return mid
  }

  const edgeParts: string[] = []
  for (const e of opts.edges) {
    const src = boxById.get(e.source)
    const dst = boxById.get(e.target)
    if (!src || !dst) continue

    const style = (e.style ?? {}) as Record<string, unknown>
    const stroke = typeof style.stroke === 'string' ? style.stroke : '#64748b'
    const strokeWidth = typeof style.strokeWidth === 'number' ? style.strokeWidth : 1.8
    const dash = typeof style.strokeDasharray === 'string' ? style.strokeDasharray : ''
    const markerId = markerIdFor(stroke)

    const sx = opts.direction === 'TB' ? src.x + offsetX + src.width / 2 : src.x + offsetX + src.width
    const sy = opts.direction === 'TB' ? src.y + offsetY + src.height : src.y + offsetY + src.height / 2
    const tx = opts.direction === 'TB' ? dst.x + offsetX + dst.width / 2 : dst.x + offsetX
    const ty = opts.direction === 'TB' ? dst.y + offsetY : dst.y + offsetY + dst.height / 2

    let d: string
    let midX: number
    let midY: number
    if (opts.direction === 'TB') {
      const dy = Math.max(36, Math.abs(ty - sy) * 0.48)
      d = `M ${sx} ${sy} C ${sx} ${sy + dy}, ${tx} ${ty - dy}, ${tx} ${ty}`
      midX = (sx + tx) / 2
      midY = (sy + ty) / 2
    } else {
      const dx = Math.max(44, Math.abs(tx - sx) * 0.48)
      d = `M ${sx} ${sy} C ${sx + dx} ${sy}, ${tx - dx} ${ty}, ${tx} ${ty}`
      midX = (sx + tx) / 2
      midY = (sy + ty) / 2
    }

    edgeParts.push(
      `<path d="${d}" fill="none" stroke="${escapeXml(stroke)}" stroke-width="${strokeWidth}"${
        dash ? ` stroke-dasharray="${escapeXml(dash)}"` : ''
      } marker-end="url(#${markerId})" />`
    )

    const lbl = typeof e.label === 'string' ? e.label.trim() : ''
    if (lbl) {
      const pillW = Math.max(40, lbl.length * 6.2 + 12)
      edgeParts.push(
        `<rect x="${(midX - pillW / 2).toFixed(1)}" y="${(midY - 9).toFixed(1)}" width="${pillW.toFixed(1)}" height="18" rx="5" fill="#ffffff" stroke="${escapeXml(stroke)}" stroke-width="0.9" />` +
          `<text x="${midX.toFixed(1)}" y="${(midY + 3.5).toFixed(1)}" text-anchor="middle" font-family="Segoe UI, Arial, sans-serif" font-size="9.5" font-weight="700" fill="${escapeXml(stroke)}">${escapeXml(lbl)}</text>`
      )
    }
  }

  const nodeParts: string[] = []
  for (const b of boxes) {
    const nx = b.x + offsetX
    const ny = b.y + offsetY
    const badgeW = Math.min(120, Math.max(44, b.badge.length * 6.5 + 12))
    let body =
      `<rect x="${nx}" y="${ny}" width="${b.width}" height="${b.height}" rx="10" fill="${b.fill}" stroke="${b.stroke}" stroke-width="1.5"${
        b.dashed ? ' stroke-dasharray="5 3"' : ''
      } />` +
      `<rect x="${nx + 10}" y="${ny + 9}" width="${badgeW}" height="17" rx="4" fill="${b.badgeBg}" />` +
      `<text x="${nx + 16}" y="${ny + 21}" font-family="Segoe UI, Arial, sans-serif" font-size="9.5" font-weight="700" fill="${b.badgeText}">${escapeXml(b.badge)}</text>`

    if (b.meta) {
      body += `<text x="${nx + b.width - 10}" y="${ny + 21}" text-anchor="end" font-family="Consolas, monospace" font-size="9.5" font-weight="700" fill="#475569">${escapeXml(b.meta)}</text>`
    }

    b.titleLines.forEach((line, idx) => {
      body += `<text x="${nx + 10}" y="${ny + 42 + idx * 14}" font-family="Consolas, monospace" font-size="11.5" font-weight="700" fill="#0f172a">${escapeXml(line)}</text>`
    })

    const extraStartY = ny + 46 + b.titleLines.length * 14
    b.extraLines.forEach((line, idx) => {
      body += `<text x="${nx + 10}" y="${extraStartY + idx * 15}" font-family="Segoe UI, Arial, sans-serif" font-size="10" fill="#475569">${escapeXml(line)}</text>`
    })

    nodeParts.push(body)
  }

  const markerDefs: string[] = []
  for (const [color, mid] of colorMarkers.entries()) {
    markerDefs.push(
      `<marker id="${mid}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6.5" markerHeight="6.5" orient="auto-start-reverse">` +
        `<path d="M 0 1 L 10 5 L 0 9 z" fill="${escapeXml(color)}" />` +
        `</marker>`
    )
  }

  const legendParts: string[] = []
  if (opts.legendItems && opts.legendItems.length > 0) {
    const ly = totalH - LEGEND_H
    legendParts.push(`<line x1="0" y1="${ly}" x2="${totalW}" y2="${ly}" stroke="#e2e8f0" stroke-width="1" />`)
    let lx = 24
    for (const item of opts.legendItems) {
      legendParts.push(
        `<line x1="${lx}" y1="${ly + 21}" x2="${lx + 18}" y2="${ly + 21}" stroke="${escapeXml(item.color)}" stroke-width="2.5"${
          item.dashed ? ' stroke-dasharray="4 3"' : ''
        } />` +
          `<text x="${lx + 24}" y="${ly + 24.5}" font-family="Segoe UI, Arial, sans-serif" font-size="11" font-weight="600" fill="#334155">${escapeXml(item.label)}</text>`
      )
      lx += Math.max(95, item.label.length * 7 + 44)
    }
  }

  const timestamp = formatLocalDateTimeLabel()
  const warningPart = warningText
    ? `<g id="warning-banner"><rect x="0" y="${HEADER_H}" width="${totalW}" height="${BANNER_H}" fill="#fef3c7" /><line x1="0" y1="${HEADER_H + BANNER_H}" x2="${totalW}" y2="${HEADER_H + BANNER_H}" stroke="#f59e0b" stroke-width="1" /><text x="24" y="${HEADER_H + 19}" font-family="Segoe UI, Arial, sans-serif" font-size="11" font-weight="700" fill="#92400e">⚠ ${escapeXml(warningText)}</text></g>`
    : ''
  const svg = [
    `<?xml version="1.0" encoding="UTF-8"?>`,
    `<svg xmlns="http://www.w3.org/2000/svg" width="${totalW}" height="${totalH}" viewBox="0 0 ${totalW} ${totalH}">`,
    `<defs>${markerDefs.join('')}</defs>`,
    `<rect width="${totalW}" height="${totalH}" fill="#ffffff" />`,
    `<rect x="0" y="0" width="${totalW}" height="${HEADER_H}" fill="#f8fafc" />`,
    `<line x1="0" y1="${HEADER_H}" x2="${totalW}" y2="${HEADER_H}" stroke="#e2e8f0" stroke-width="1" />`,
    `<text x="24" y="28" font-family="Segoe UI, Arial, sans-serif" font-size="16" font-weight="700" fill="#0f172a">${escapeXml(opts.title)}</text>`,
    opts.subtitle
      ? `<text x="24" y="48" font-family="Segoe UI, Arial, sans-serif" font-size="11.5" fill="#475569">${escapeXml(opts.subtitle)}</text>`
      : '',
    `<text x="${totalW - 24}" y="28" text-anchor="end" font-family="Segoe UI, Arial, sans-serif" font-size="11" font-weight="700" fill="#059669">TejonMap</text>`,
    `<text x="${totalW - 24}" y="46" text-anchor="end" font-family="Segoe UI, Arial, sans-serif" font-size="10" fill="#64748b">${escapeXml(timestamp)}</text>`,
    warningPart,
    `<g id="edges">${edgeParts.join('')}</g>`,
    `<g id="nodes">${nodeParts.join('')}</g>`,
    legendParts.length > 0 ? `<g id="legend">${legendParts.join('')}</g>` : '',
    `</svg>`,
  ]
    .filter(Boolean)
    .join('\r\n')

  return { svg, width: totalW, height: totalH }
}

/** Rasterize a standalone SVG into a HiDPI PNG data URL using an offscreen canvas. */
export async function renderSvgToPngBase64(
  svg: string,
  width: number,
  height: number
): Promise<{ dataUrl: string; scale: number; lowReadability: boolean }> {
  const { scale, pixelWidth, pixelHeight, lowReadability } = computePngExportScale(width, height)
  const canvas = document.createElement('canvas')
  canvas.width = pixelWidth
  canvas.height = pixelHeight
  const ctx = canvas.getContext('2d')
  if (!ctx) {
    throw new Error('Canvas 2D context unavailable')
  }

  const encoded = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
  const img = new Image()
  await new Promise<void>((resolve, reject) => {
    img.onload = () => resolve()
    img.onerror = () => reject(new Error('Failed to rasterize SVG diagram'))
    img.src = encoded
  })

  ctx.fillStyle = '#ffffff'
  ctx.fillRect(0, 0, canvas.width, canvas.height)
  ctx.scale(scale, scale)
  ctx.drawImage(img, 0, 0, width, height)
  return { dataUrl: canvas.toDataURL('image/png'), scale, lowReadability }
}

function triggerBrowserDownload(filename: string, href: string): string {
  const a = document.createElement('a')
  a.href = href
  a.download = filename
  a.click()
  return filename
}

/** Export any laid-out Architecture Map or SQL Cascade diagram as SVG or HiDPI PNG. */
export async function exportDiagramImage(
  opts: DiagramExportOptions & { format: 'png' | 'svg'; filenameBase: string }
): Promise<DiagramExportResult> {
  const safeBase = (opts.filenameBase || 'tejonmap-diagram').replace(/[^a-zA-Z0-9_-]+/g, '_')
  const { svg, width, height } = buildDiagramSVG(opts)

  if (opts.format === 'svg') {
    const filename = `${safeBase}.svg`
    const path =
      typeof getApi().saveTextExportFile === 'function'
        ? await api.saveTextExportFile(filename, 'SVG (*.svg)', '*.svg', svg)
        : triggerBrowserDownload(filename, `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`)
    return { path, scale: 1, lowReadability: false }
  }

  const filename = `${safeBase}.png`
  const { dataUrl, scale, lowReadability } = await renderSvgToPngBase64(svg, width, height)
  const path =
    typeof getApi().saveBinaryExportFile === 'function'
      ? await api.saveBinaryExportFile(filename, 'PNG (*.png)', '*.png', dataUrl)
      : triggerBrowserDownload(filename, dataUrl)
  return { path, scale, lowReadability }
}
