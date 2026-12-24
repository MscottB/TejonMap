import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetI18nForTests, setLocale } from '../i18n'
import type { AuditReport, ServerView } from '../types/api'
import AmberOverrideModal from './AmberOverrideModal.vue'

function makeServer(): ServerView {
  return {
    id: 'srv-amber-1',
    name: 'SQL-AMBER-01',
    engine: 'mssql',
    engine_version: '16.0',
    engine_major_version: 16,
    engine_edition: 'Developer',
    host: '10.0.0.5',
    port: 1433,
    instance_name: '',
    default_db: 'master',
    auth_mode: 'sql',
    username: 'svc_cat',
    tls_mode: 'strict',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    last_audit_status: 'amber',
    last_audit_json: '',
    last_scanned_at: '',
    database_count: 2,
    scanning: false,
    ro_override_allowed: false,
    ro_override_mode: '',
    ro_override_expires_at: '',
    ro_override_reason: '',
    ro_override_ticket: '',
    ro_override_actor: '',
    ro_override_accepted_at: '',
    ro_override_expired: false,
    ro_override_audit_codes: [],
  }
}

function makeReport(messages: string[]): AuditReport {
  return {
    status: 'amber',
    engine_version: '16.0',
    engine_major_version: 16,
    engine_edition: 'Developer',
    audited_at: '2026-12-24T12:00:00Z',
    issues: messages.map((m) => ({
      code: 'EXCESSIVE_DB_ROLE',
      severity: 'amber',
      message: m,
      detail: 'Revoke role',
    })),
    warnings: [],
    recommended_ro_script: '-- script',
  }
}

describe('AmberOverrideModal', () => {
  beforeEach(() => {
    resetI18nForTests()
    setLocale('es')
  })

  afterEach(() => {
    resetI18nForTests()
    vi.restoreAllMocks()
  })

  it('G6: clears acceptance and server confirmation when findings change while open', async () => {
    const server = makeServer()
    const wrapper = mount(AmberOverrideModal, {
      props: {
        open: true,
        server,
        report: makeReport(['User belongs to db_owner in AppDB']),
      },
      global: { stubs: { teleport: true } },
    })
    await flushPromises()

    await wrapper.get('[data-testid="amber-reason-input"]').setValue('Motivo valido de prueba para catalogo')
    await wrapper.get('[data-testid="amber-responsibility-checkbox"]').setValue(true)
    await wrapper.get('[data-testid="amber-confirm-name-input"]').setValue(server.name)
    await flushPromises()

    expect((wrapper.get('[data-testid="confirm-amber-override-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    // Findings change while modal remains open.
    await wrapper.setProps({
      report: makeReport([
        'User belongs to db_owner in AppDB',
        'User belongs to db_owner in PayrollDB',
      ]),
    })
    await flushPromises()

    expect((wrapper.get('[data-testid="amber-responsibility-checkbox"]').element as HTMLInputElement).checked).toBe(false)
    expect((wrapper.get('[data-testid="amber-confirm-name-input"]').element as HTMLInputElement).value).toBe('')
    expect((wrapper.get('[data-testid="confirm-amber-override-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(wrapper.find('[data-testid="amber-findings-changed-notice"]').exists()).toBe(true)
  })
})
