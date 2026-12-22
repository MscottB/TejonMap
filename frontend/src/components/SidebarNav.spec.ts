import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SidebarNav from './SidebarNav.vue'
import { resetI18nForTests, setLocale } from '../i18n'
import { computeVisibleNavCount } from '../utils/sidebarOverflow'

describe('SidebarNav zero-scroll adaptive layout', () => {
  const origResizeObserver = globalThis.ResizeObserver

  beforeEach(() => {
    resetI18nForTests()
    setLocale('es')
  })

  afterEach(() => {
    globalThis.ResizeObserver = origResizeObserver
    resetI18nForTests()
    vi.restoreAllMocks()
  })

  it('computeVisibleNavCount shows all items when unconstrained or fitting, and overflows when tight', () => {
    expect(computeVisibleNavCount(7, 0)).toBe(7)
    expect(computeVisibleNavCount(7, 360)).toBe(7)
    expect(computeVisibleNavCount(12, 260)).toBeLessThan(12)
    expect(computeVisibleNavCount(12, 260)).toBeGreaterThanOrEqual(2)
  })

  it('renders with overflow-hidden (no vertical scrollbar) and exposes all 7 modules + tools directly', () => {
    const wrapper = mount(SidebarNav, {
      props: {
        activeTab: 'servers',
        vaultUnlocked: true,
        passphraseEnabled: false,
        appVersion: '2.8.0',
      },
    })

    const aside = wrapper.get('[data-testid="sidebar-nav"]')
    expect(aside.classes()).toContain('overflow-hidden')
    expect(aside.classes()).not.toContain('overflow-y-auto')

    for (const id of ['servers', 'map', 'explorer', 'access', 'applications', 'logbook', 'history', 'queries', 'context', 'reports']) {
      expect(wrapper.find(`[data-testid="nav-${id}"]`).exists()).toBe(true)
    }
    expect(wrapper.find('[data-testid="nav-more-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="nav-bundle-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="nav-ai-settings"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="nav-vault-passphrase"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="nav-updates"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="nav-help-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="nav-about-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="locale-selector"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="readonly-shield-indicator"]').exists()).toBe(true)

    wrapper.unmount()
  })

  it('moves excess modules into a teleported More flyout when vertical space is constrained', async () => {
    let roCallback: ResizeObserverCallback | null = null
    class MockResizeObserver {
      constructor(cb: ResizeObserverCallback) {
        roCallback = cb
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    }
    globalThis.ResizeObserver = MockResizeObserver as unknown as typeof ResizeObserver

    const wrapper = mount(SidebarNav, {
      attachTo: document.body,
      props: {
        activeTab: 'servers',
        vaultUnlocked: true,
        passphraseEnabled: false,
        appVersion: '2.8.0',
      },
    })

    expect(roCallback).not.toBeNull()
    roCallback!(
      [{ contentRect: { height: 180 } } as ResizeObserverEntry],
      {} as ResizeObserver
    )
    await flushPromises()

    const moreBtn = wrapper.find('[data-testid="nav-more-btn"]')
    expect(moreBtn.exists()).toBe(true)
    expect(wrapper.find('[data-testid="nav-context"]').exists()).toBe(false)

    await moreBtn.trigger('click')
    await flushPromises()

    const flyout = document.body.querySelector('[data-testid="nav-more-menu"]')
    expect(flyout).not.toBeNull()
    const overflowContextBtn = flyout?.querySelector<HTMLButtonElement>('[data-testid="nav-context"]')
    expect(overflowContextBtn).not.toBeNull()

    overflowContextBtn?.click()
    await flushPromises()

    expect(wrapper.emitted('select-tab')?.[0]).toEqual(['context'])
    expect(document.body.querySelector('[data-testid="nav-more-menu"]')).toBeNull()

    wrapper.unmount()
  })
})
