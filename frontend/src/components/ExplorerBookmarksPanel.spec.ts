import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ExplorerBookmarksPanel from './ExplorerBookmarksPanel.vue'
import type { CatalogBookmarkRecord } from '../types/api'

function makeBm(over: Partial<CatalogBookmarkRecord>): CatalogBookmarkRecord {
  return {
    id: over.id ?? `bm-${over.target_id}`,
    target_kind: over.target_kind ?? 'database',
    target_id: over.target_id ?? 'db-1',
    server_id: over.server_id ?? 'srv-1',
    database_id: over.database_id ?? '',
    label: over.label ?? 'Item',
    group_name: over.group_name ?? '',
    tags: over.tags ?? [],
    is_favorite: over.is_favorite ?? false,
    recommended_account: over.recommended_account ?? '',
    notes: over.notes ?? '',
    created_at: '',
    updated_at: '',
    ...over,
  }
}

describe('ExplorerBookmarksPanel storage sizing', () => {
  it('shows deduplicated panel/group totals, per-item breakdown tooltips, and sorts by size descending', async () => {
    const bookmarks: CatalogBookmarkRecord[] = [
      makeBm({
        target_kind: 'server',
        target_id: 'srv-1',
        server_id: 'srv-1',
        label: 'Prod SQL',
        group_name: 'Core',
        size_mb: 2048,
        storage_data_mb: 1500,
        storage_index_mb: 300,
        storage_log_mb: 200,
        storage_free_mb: 48,
      }),
      // Inside srv-1 -> must NOT double-count in Core group or panel total.
      makeBm({
        target_kind: 'database',
        target_id: 'db-1',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'ERP',
        group_name: 'Core',
        size_mb: 1024,
        storage_data_mb: 900,
        storage_index_mb: 124,
      }),
      makeBm({
        target_kind: 'object',
        target_id: 'obj-events',
        server_id: 'srv-2',
        database_id: 'db-events',
        label: 'dbo.Events',
        group_name: 'Logs',
        size_mb: 512,
        storage_data_mb: 350,
        storage_index_mb: 62,
        storage_lob_mb: 100,
      }),
      makeBm({
        target_kind: 'routine',
        target_id: 'rt-close',
        server_id: 'srv-2',
        database_id: 'db-events',
        label: 'dbo.sp_Close',
        group_name: 'Logs',
      }),
    ]

    const wrapper = mount(ExplorerBookmarksPanel, { props: { bookmarks } })

    // Panel total = 2048 (srv-1, db-1 deduplicated) + 512 (obj-events) = 2560 MB = 2.50 GB
    expect(wrapper.get('[data-testid="bookmarks-total-size"]').text()).toBe('2.50 GB')
    expect(wrapper.get('[data-testid="bookmark-group-size-core"]').text()).toBe('2.00 GB')
    expect(wrapper.get('[data-testid="bookmark-group-size-logs"]').text()).toBe('512.0 MB')
    expect(wrapper.get('[data-testid="bookmark-size-srv-1"]').text()).toBe('2.00 GB')
    expect(wrapper.get('[data-testid="bookmark-size-srv-1"]').attributes('title')).toContain('1.46 GB')
    expect(wrapper.get('[data-testid="bookmark-size-obj-events"]').text()).toBe('512.0 MB')
    expect(wrapper.get('[data-testid="bookmark-size-obj-events"]').attributes('title')).toContain('100.0 MB')
    expect(wrapper.find('[data-testid="bookmark-size-rt-close"]').exists()).toBe(false)

    // Switch to size_desc and verify Core (2 GB) precedes Logs (512 MB) and items sort largest first.
    await wrapper.get('[data-testid="bookmarks-sort-select"]').setValue('size_desc')
    const groups = wrapper.findAll('[data-testid^="bookmark-group-"]').filter((el) =>
      ['bookmark-group-core', 'bookmark-group-logs'].includes(el.attributes('data-testid') ?? '')
    )
    expect(groups.map((g) => g.attributes('data-testid'))).toEqual(['bookmark-group-core', 'bookmark-group-logs'])
  })
})
