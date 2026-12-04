import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SecurityAuditLogModal from './SecurityAuditLogModal.vue'
import {
  resetApiOverride,
  setApiOverride,
  type SecurityAuditFilter,
  type SecurityAuditPage,
  type SecurityAuditRecord,
  type SecurityAuditVerification,
  type ServerView,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeEntry(overrides: Partial<SecurityAuditRecord> = {}): SecurityAuditRecord {
  return {
    seq: 1,
    id: 'evt-1',
    occurred_at: '2026-12-04T18:00:00Z',
    event_type: 'amber_override_granted',
    severity: 'warning',
    workspace_id: 'default',
    actor_os: 'CORP\\alice',
    server_id: 'srv-1',
    server_name: 'Prod SQL 01',
    database_name: 'ERP',
    summary: 'Granted AMBER catalog-only override (single_scan) for Prod SQL 01',
    details_json: '{"mode":"single_scan","ticket_id":"CHG-101"}',
    prev_hash: '0'.repeat(64),
    entry_hash: 'a'.repeat(64),
    ...overrides,
  }
}

function makeServer(id: string, name: string): ServerView {
  return {
    id,
    name,
    engine: 'mssql',
    engine_version: '16.0',
    engine_major_version: 16,
    engine_edition: 'Standard',
    host: '10.0.0.10',
    port: 1433,
    instance_name: '',
    default_db: 'master',
    auth_mode: 'sql',
    username: 'tejonmap_ro',
    tls_mode: 'true',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    last_audit_status: 'green',
    last_audit_json: '',
    last_scanned_at: '',
    database_count: 1,
    scanning: false,
  }
}

describe('SecurityAuditLogModal', () => {
  beforeEach(() => {
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('loads audit log and valid SHA-256 verification status, filters entries, and exports CSV/JSON', async () => {
    const entries = [
      makeEntry({
        seq: 2,
        id: 'evt-2',
        event_type: 'amber_override_granted',
        severity: 'warning',
        summary: 'Approved temporary exception with ticket CHG-101',
      }),
      makeEntry({
        seq: 1,
        id: 'evt-1',
        event_type: 'disclaimer_accepted',
        severity: 'info',
        server_id: '',
        server_name: '',
        database_name: '',
        summary: 'Accepted commercial EULA 2026-12-pergamio-v1',
        details_json: '{"eula_version":"2026-12-pergamio-v1"}',
      }),
    ]

    const listSecurityAuditLog = vi.fn(async (filter: SecurityAuditFilter): Promise<SecurityAuditPage> => {
      const filtered = entries.filter((item) => {
        if (filter.event_type && item.event_type !== filter.event_type) return false
        if (filter.severity && item.severity !== filter.severity) return false
        if (filter.search && !item.summary.toLowerCase().includes(filter.search.toLowerCase())) return false
        return true
      })
      return { entries: filtered, total: filtered.length }
    })

    const verifySecurityAuditLog = vi.fn(async (): Promise<SecurityAuditVerification> => ({
      valid: true,
      total_entries: 2,
      first_broken_seq: 0,
      detail: 'verified 2 entries',
    }))

    const exportSecurityAuditLog = vi
      .fn()
      .mockResolvedValueOnce('C:/exports/tejonmap-security-audit.csv')
      .mockResolvedValueOnce('C:/exports/tejonmap-security-audit.json')

    setApiOverride({
      ...createFallbackMockApi(),
      listSecurityAuditLog,
      verifySecurityAuditLog,
      exportSecurityAuditLog,
    } as TejonApi)

    const wrapper = mount(SecurityAuditLogModal, {
      props: {
        open: true,
        servers: [makeServer('srv-1', 'Prod SQL 01')],
      },
    })
    await flushPromises()

    expect(listSecurityAuditLog).toHaveBeenCalledTimes(1)
    expect(verifySecurityAuditLog).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="audit-chain-valid"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="audit-chain-status"]').text()).toContain('2')
    expect(wrapper.text()).toContain('Approved temporary exception with ticket CHG-101')
    expect(wrapper.text()).toContain('Accepted commercial EULA 2026-12-pergamio-v1')

    // Apply event_type, severity, and search filters
    await wrapper.find('[data-testid="audit-filter-event-type"]').setValue('amber_override_granted')
    await flushPromises()
    await wrapper.find('[data-testid="audit-filter-severity"]').setValue('warning')
    await flushPromises()
    await wrapper.find('[data-testid="audit-filter-search"]').setValue('CHG-101')
    await flushPromises()

    expect(listSecurityAuditLog).toHaveBeenLastCalledWith(
      expect.objectContaining({
        event_type: 'amber_override_granted',
        severity: 'warning',
        search: 'CHG-101',
        offset: 0,
      })
    )
    expect(wrapper.find('[data-testid="audit-entry-row-2"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="audit-entry-row-1"]').exists()).toBe(false)

    // Export CSV and JSON with active filters
    await wrapper.find('[data-testid="audit-export-csv-btn"]').trigger('click')
    await flushPromises()
    expect(exportSecurityAuditLog).toHaveBeenCalledWith(
      'csv',
      expect.objectContaining({
        event_type: 'amber_override_granted',
        severity: 'warning',
        search: 'CHG-101',
      })
    )
    expect(wrapper.find('[data-testid="audit-export-notice"]').text()).toContain(
      'C:/exports/tejonmap-security-audit.csv'
    )

    await wrapper.find('[data-testid="audit-export-json-btn"]').trigger('click')
    await flushPromises()
    expect(exportSecurityAuditLog).toHaveBeenCalledWith(
      'json',
      expect.objectContaining({
        event_type: 'amber_override_granted',
        severity: 'warning',
        search: 'CHG-101',
      })
    )
    expect(wrapper.find('[data-testid="audit-export-notice"]').text()).toContain(
      'C:/exports/tejonmap-security-audit.json'
    )

    wrapper.unmount()
  })

  it('displays compromised chain warning with first_broken_seq when hash verification fails', async () => {
    setApiOverride({
      ...createFallbackMockApi(),
      listSecurityAuditLog: vi.fn().mockResolvedValue({
        entries: [makeEntry({ seq: 3, event_type: 'scan_started', severity: 'info' })],
        total: 3,
      }),
      verifySecurityAuditLog: vi.fn().mockResolvedValue({
        valid: false,
        total_entries: 3,
        first_broken_seq: 2,
        detail: 'entry_hash mismatch at seq 2',
      }),
    } as TejonApi)

    const wrapper = mount(SecurityAuditLogModal, {
      props: {
        open: true,
        servers: [],
      },
    })
    await flushPromises()

    const compromised = wrapper.find('[data-testid="audit-chain-compromised"]')
    expect(compromised.exists()).toBe(true)
    expect(compromised.text()).toContain('2')
    expect(compromised.text()).toContain('entry_hash mismatch at seq 2')
    wrapper.unmount()
  })
})
