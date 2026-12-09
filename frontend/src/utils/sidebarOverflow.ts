/**
 * Computes how many primary navigation items fit cleanly inside the available
 * vertical space without introducing a scrollbar.
 *
 * When `availableHeightPx <= 0` (SSR / jsdom tests), returns `totalItems` so
 * every navigation item stays mounted and directly reachable.
 */
export function computeVisibleNavCount(totalItems: number, availableHeightPx: number): number {
  if (totalItems <= 0) return 0
  if (availableHeightPx <= 0) return totalItems

  const sectionChromePx = 44 // 2 compact section labels + divider spacing
  const itemRowPx = 32
  const moreButtonPx = 36

  if (totalItems * itemRowPx + sectionChromePx <= availableHeightPx) {
    return totalItems
  }
  const availableForItems = availableHeightPx - sectionChromePx - moreButtonPx
  return Math.max(2, Math.floor(availableForItems / itemRowPx))
}
