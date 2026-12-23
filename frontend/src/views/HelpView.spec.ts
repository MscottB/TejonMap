import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { HELP_CAPABILITIES, HELP_TASKS } from '../data/helpContent'
import { setLocale } from '../i18n'
import { useAppStore } from '../stores/app'
import HelpView from './HelpView.vue'

describe('HelpView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('es')
  })

  it('renders all 12 module guides, processes, glossary, shortcuts, and troubleshooting', () => {
    const wrapper = mount(HelpView)
    expect(wrapper.find('[data-testid="help-view"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid^="help-module-"]')).toHaveLength(12)
    expect(wrapper.find('[data-testid="help-module-reports"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="help-shot-reports"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid^="help-shot-"]')).toHaveLength(12)
    expect(wrapper.find('[data-testid="help-capability-reports"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="help-shot-applications"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="help-glossary-item"]').length).toBeGreaterThanOrEqual(23)
    expect(wrapper.text()).toContain('tejonmap_ro')
    expect(wrapper.text()).toContain('M-Schema')
    expect(wrapper.text()).toContain('Ed25519')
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
    expect(wrapper.findAll('[data-testid^="help-module-"]')).toHaveLength(12)
    wrapper.unmount()
  })

  it('shows one capability row per feature with what each engine needs', async () => {
    const wrapper = mount(HelpView)
    const section = wrapper.find('[data-testid="help-capabilities"]')
    expect(section.findAll('[data-testid^="help-capability-"]')).toHaveLength(HELP_CAPABILITIES.length)

    const activity = section.find('[data-testid="help-capability-activity"]').text()
    expect(activity).toContain('VIEW SERVER STATE')
    expect(activity).toContain('track_functions')
    expect(activity).toContain('pg_cron')

    await wrapper.find('[data-testid="help-search-input"]').setValue('pg_cron')
    expect(wrapper.find('[data-testid="help-capability-activity"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="help-capability-scan"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="help-process-proc-7"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="help-process-proc-1"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('offers a task index whose entries jump to an existing section and hides it while searching', async () => {
    const original = Element.prototype.scrollIntoView
    const scrolled: string[] = []
    Element.prototype.scrollIntoView = function (this: Element) {
      scrolled.push(this.id)
    }
    const wrapper = mount(HelpView, { attachTo: document.body })
    try {
      expect(wrapper.findAll('[data-testid^="help-process-"]')).toHaveLength(15)
      expect(wrapper.findAll('[data-testid^="help-task-t"]')).toHaveLength(HELP_TASKS.length)
      for (const task of HELP_TASKS) {
        expect(document.getElementById(`help-section-${task.target}`), task.target).not.toBeNull()
      }

      await wrapper.find('[data-testid="help-task-t9"]').trigger('click')
      expect(scrolled).toEqual(['help-section-proc-8'])

      await wrapper.find('[data-testid="help-search-input"]').setValue('Graph-RAG')
      expect(wrapper.find('[data-testid="help-task-index"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      Element.prototype.scrollIntoView = original
    }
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

    await wrapper.find('[data-testid="help-goto-reports"]').trigger('click')
    expect(appStore.activeTab).toBe('reports')
    wrapper.unmount()
  })
})
