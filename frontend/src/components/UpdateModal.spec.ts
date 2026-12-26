import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it } from 'vitest'
import { resetI18nForTests } from '../i18n'
import UpdateModal from './UpdateModal.vue'
import type { UpdateCheckResult, UpdateSettings } from '../types/api'

const baseSettings: UpdateSettings = {
  auto_check_updates: true,
  blocked_by_policy: false,
  current_version: '2.4.0',
  install_mode: 'installed',
  repo_url: 'https://github.com/MscottB/TejonMap/releases',
}

describe('UpdateModal', () => {
  beforeEach(() => {
    resetI18nForTests()
  })

  it('always displays current version and up-to-date status when no newer release exists', () => {
    const checkResult: UpdateCheckResult = {
      current_version: '2.4.0',
      latest_version: '2.4.0',
      update_available: false,
      release_notes: '',
      release_url: 'https://github.com/MscottB/TejonMap/releases/tag/v2.4.0',
      published_at: '2026-12-07T10:00:00Z',
      installer_name: '',
      installer_size: 0,
      install_mode: 'installed',
      checked_at: '2026-12-07T10:05:00Z',
    }

    const wrapper = mount(UpdateModal, {
      props: {
        open: true,
        appVersion: '2.4.0',
        settings: baseSettings,
        checkResult,
        checking: false,
        downloading: false,
        progress: null,
        error: null,
      },
    })

    expect(wrapper.find('[data-testid="update-current-version"]').text()).toContain('v2.4.0')
    expect(wrapper.find('[data-testid="update-uptodate-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="update-install-btn"]').exists()).toBe(false)
  })

  it('renders current -> latest transition, safe plain-text release notes, and emits download-install', async () => {
    const checkResult: UpdateCheckResult = {
      current_version: '2.4.0',
      latest_version: '2.5.0',
      update_available: true,
      release_notes: '- Instalador mejorado.\n- <img src=x onerror=alert(1)>',
      release_url: 'https://github.com/MscottB/TejonMap/releases/tag/v2.5.0',
      published_at: '2026-12-08T10:00:00Z',
      installer_name: 'TejonMap-2.5.0-windows-amd64-setup.exe',
      installer_size: 26_000_000,
      install_mode: 'installed',
      checked_at: '2026-12-08T10:05:00Z',
    }

    const wrapper = mount(UpdateModal, {
      props: {
        open: true,
        appVersion: '2.4.0',
        settings: baseSettings,
        checkResult,
        checking: false,
        downloading: false,
        progress: null,
        error: null,
      },
    })

    expect(wrapper.find('[data-testid="update-current-version"]').text()).toContain('v2.4.0')
    expect(wrapper.find('[data-testid="update-latest-version"]').text()).toContain('v2.5.0')
    const notesEl = wrapper.find('[data-testid="update-release-notes"]')
    expect(notesEl.text()).toContain('Instalador mejorado.')
    expect(notesEl.find('img').exists()).toBe(false)

    await wrapper.find('[data-testid="update-install-btn"]').trigger('click')
    expect(wrapper.emitted('download-install')).toBeTruthy()
  })

  it('shows portable notice, download progress with cancel, and respects IT policy block', async () => {
    const wrapper = mount(UpdateModal, {
      props: {
        open: true,
        appVersion: '2.4.0',
        settings: { ...baseSettings, install_mode: 'portable', blocked_by_policy: true },
        checkResult: null,
        checking: false,
        downloading: true,
        progress: { phase: 'downloading', percent: 60, downloaded_bytes: 12_000_000, total_bytes: 20_000_000 },
        error: null,
      },
    })

    expect(wrapper.find('[data-testid="update-current-version"]').text()).toContain('v2.4.0')
    expect(wrapper.find('[data-testid="update-policy-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="update-autocheck-toggle"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="update-progress-panel"]').exists()).toBe(true)

    await wrapper.find('[data-testid="update-cancel-download-btn"]').trigger('click')
    expect(wrapper.emitted('cancel-download')).toBeTruthy()
  })

  it('strips inline markdown safely and shows release notes even when up to date', () => {
    const checkResult: UpdateCheckResult = {
      current_version: '2.40.5',
      latest_version: '2.40.5',
      update_available: false,
      release_notes: '- **Dueños visibles:** soporte para *escritura* y `DENY`.\n- <script>alert(1)</script>',
      release_url: 'https://github.com/MscottB/TejonMap/releases/tag/v2.40.5',
      published_at: '2026-12-26T00:46:25Z',
      installer_name: '',
      installer_size: 0,
      install_mode: 'installed',
      checked_at: '2026-12-26T01:00:00Z',
    }

    const wrapper = mount(UpdateModal, {
      props: {
        open: true,
        appVersion: '2.40.5',
        settings: { ...baseSettings, current_version: '2.40.5' },
        checkResult,
        checking: false,
        downloading: false,
        progress: null,
        error: null,
      },
    })

    expect(wrapper.find('[data-testid="update-uptodate-panel"]').exists()).toBe(true)
    const notesEl = wrapper.find('[data-testid="update-release-notes"]')
    expect(notesEl.exists()).toBe(true)
    expect(notesEl.text()).toContain('Dueños visibles: soporte para escritura y DENY.')
    expect(notesEl.text()).not.toContain('**')
    expect(notesEl.text()).not.toContain('`')
    expect(notesEl.find('script').exists()).toBe(false)
  })
})
