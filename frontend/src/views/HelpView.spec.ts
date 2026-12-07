import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { setLocale } from '../i18n'
import { useAppStore } from '../stores/app'
import HelpView from './HelpView.vue'

describe('HelpView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('es')
  })

  it('renders all 8 module guides, processes, glossary, shortcuts, and troubleshooting', () => {
    const wrapper = mount(HelpView)
    expect(wrapper.find('[data-testid="help-view"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid^="help-module-"]')).toHaveLength(8)
    expect(wrapper.findAll('[data-testid="help-glossary-item"]').length).toBeGreaterThanOrEqual(18)
    expect(wrapper.text()).toContain('tejonmap_ro')
    wrapper.unmount()
  })

  it('filters content live via offline search and supports empty state + clear', async () => {
    const wrapper = mount(HelpView)
    const input = wrapper.find('[data-testid="help-search-input"]')

    await input.setValue('Graph-RAG')
    expect(wrapper.find('[data-testid="help-search-count"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="help-module-context"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="help-module-servers"]').exists()).toBe(false)

    await input.setValue('zzzz-no-match-term')
    expect(wrapper.find('[data-testid="help-search-empty"]').exists()).toBe(true)

    await wrapper.find('[data-testid="help-search-clear"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="help-module-"]')).toHaveLength(8)
    wrapper.unmount()
  })

  it('opens and closes the screenshot lightbox via click and Escape key', async () => {
    const wrapper = mount(HelpView, { attachTo: document.body })
    expect(wrapper.find('[data-testid="help-lightbox"]').exists()).toBe(false)

    await wrapper.find('[data-testid="help-shot-servers"]').trigger('click')
    expect(wrapper.find('[data-testid="help-lightbox"]').exists()).toBe(true)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="help-lightbox"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('navigates directly to target module tabs and modals from module cards', async () => {
    const appStore = useAppStore()
    const wrapper = mount(HelpView)

    await wrapper.find('[data-testid="help-goto-queries"]').trigger('click')
    expect(appStore.activeTab).toBe('queries')

    await wrapper.find('[data-testid="help-goto-bundles"]').trigger('click')
    expect(appStore.showBundleModal).toBe(true)

    await wrapper.find('[data-testid="help-goto-updates"]').trigger('click')
    expect(appStore.showUpdateModal).toBe(true)
    wrapper.unmount()
  })
})
