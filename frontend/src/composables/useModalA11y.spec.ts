import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, KeepAlive, nextTick, ref } from 'vue'
import { resetModalStackForTests, useModalA11y } from './useModalA11y'

describe('useModalA11y stacked modal management', () => {
  afterEach(() => {
    resetModalStackForTests()
    document.body.innerHTML = ''
  })

  it('closes only the top stacked modal on Escape, traps Tab, and restores focus', async () => {
    const outerTrigger = document.createElement('button')
    outerTrigger.textContent = 'Trigger'
    document.body.appendChild(outerTrigger)
    outerTrigger.focus()

    const TestHarness = defineComponent({
      setup() {
        const firstOpen = ref(false)
        const secondOpen = ref(false)
        const dismissible = ref(true)
        const firstRef = ref<HTMLElement | null>(null)
        const secondRef = ref<HTMLElement | null>(null)

        useModalA11y({
          open: firstOpen,
          containerRef: firstRef,
          dismissible,
          onClose: () => {
            firstOpen.value = false
          },
        })
        useModalA11y({
          open: secondOpen,
          containerRef: secondRef,
          dismissible: true,
          onClose: () => {
            secondOpen.value = false
          },
        })

        return { firstOpen, secondOpen, dismissible, firstRef, secondRef }
      },
      template: `
        <div>
          <div v-if="firstOpen" ref="firstRef" tabindex="-1" data-testid="modal-1">
            <button type="button" data-testid="m1-a">A</button>
            <button type="button" data-testid="m1-b">B</button>
          </div>
          <div v-if="secondOpen" ref="secondRef" tabindex="-1" data-testid="modal-2">
            <button type="button" data-testid="m2-only">Confirm</button>
          </div>
        </div>
      `,
    })

    const wrapper = mount(TestHarness, { attachTo: document.body })
    wrapper.vm.firstOpen = true
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(wrapper.find('[data-testid="m1-a"]').element)

    // Non-dismissible prevents Escape when top modal blocks dismissal.
    wrapper.vm.dismissible = false
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(wrapper.vm.firstOpen).toBe(true)

    wrapper.vm.dismissible = true
    wrapper.vm.secondOpen = true
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(wrapper.find('[data-testid="m2-only"]').element)

    // First Escape closes only modal-2 and restores focus to m1-a.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(wrapper.vm.secondOpen).toBe(false)
    expect(wrapper.vm.firstOpen).toBe(true)
    expect(document.activeElement).toBe(wrapper.find('[data-testid="m1-a"]').element)

    // Tab wraps within modal-1.
    const btnB = wrapper.find('[data-testid="m1-b"]').element as HTMLButtonElement
    btnB.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(document.activeElement).toBe(wrapper.find('[data-testid="m1-a"]').element)

    // Second Escape closes modal-1 and restores original trigger focus.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(wrapper.vm.firstOpen).toBe(false)
    expect(document.activeElement).toBe(outerTrigger)
    wrapper.unmount()
  })

  it('B4: pops deactivated KeepAlive view modal from stack so Escape closes remaining active modal', async () => {
    const KeepAliveModalView = defineComponent({
      setup() {
        const modalRef = ref<HTMLElement | null>(null)
        const open = ref(true)
        useModalA11y({ open, containerRef: modalRef, dismissible: true, onClose: () => { open.value = false } })
        return { modalRef, open }
      },
      template: `<div v-if="open" ref="modalRef" tabindex="-1"><button type="button">KA</button></div>`,
    })

    const ParentHarness = defineComponent({
      components: { KeepAlive, KeepAliveModalView },
      setup() {
        const showKA = ref(true)
        const globalOpen = ref(false)
        const globalRef = ref<HTMLElement | null>(null)
        useModalA11y({ open: globalOpen, containerRef: globalRef, dismissible: true, onClose: () => { globalOpen.value = false } })
        return { showKA, globalOpen, globalRef }
      },
      template: `
        <div>
          <KeepAlive><KeepAliveModalView v-if="showKA" /></KeepAlive>
          <div v-if="globalOpen" ref="globalRef" tabindex="-1"><button type="button">G</button></div>
        </div>
      `,
    })

    const wrapper = mount(ParentHarness, { attachTo: document.body })
    await nextTick()
    wrapper.vm.globalOpen = true
    await nextTick()
    // Deactivate KeepAlive tab while its local modal state stayed true; then press Escape -> global modal must close
    wrapper.vm.showKA = false
    await nextTick()
    wrapper.vm.globalOpen = true
    await nextTick()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(wrapper.vm.globalOpen).toBe(false)
    wrapper.unmount()
  })

  it('F40: re-registers KeepAlive modal on activation so focus, Tab trap, and Escape work again', async () => {
    const KeepAliveModalView = defineComponent({
      setup() {
        const modalRef = ref<HTMLElement | null>(null)
        const open = ref(true)
        useModalA11y({ open, containerRef: modalRef, dismissible: true, onClose: () => { open.value = false } })
        return { modalRef, open }
      },
      template: `
        <div v-if="open" ref="modalRef" tabindex="-1" data-testid="ka-modal">
          <button type="button" data-testid="ka-first">First</button>
          <button type="button" data-testid="ka-last">Last</button>
        </div>
      `,
    })

    const ParentHarness = defineComponent({
      components: { KeepAlive, KeepAliveModalView },
      setup() {
        const showKA = ref(true)
        return { showKA }
      },
      template: `<div><KeepAlive><KeepAliveModalView v-if="showKA" /></KeepAlive></div>`,
    })

    const wrapper = mount(ParentHarness, { attachTo: document.body })
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(wrapper.find('[data-testid="ka-first"]').element)

    // Deactivate then reactivate while modal stays open.
    wrapper.vm.showKA = false
    await nextTick()
    wrapper.vm.showKA = true
    await nextTick()
    await nextTick()
    await nextTick()

    expect(document.activeElement).toBe(wrapper.find('[data-testid="ka-first"]').element)

    // Tab wraps within reactivated modal.
    const last = wrapper.find('[data-testid="ka-last"]').element as HTMLButtonElement
    last.focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(document.activeElement).toBe(wrapper.find('[data-testid="ka-first"]').element)

    // Escape closes the reactivated modal.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(wrapper.find('[data-testid="ka-modal"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
