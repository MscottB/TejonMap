import { nextTick, onUnmounted, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'

export interface UseModalA11yOptions {
  open: MaybeRefOrGetter<boolean>
  containerRef: Ref<HTMLElement | null>
  dismissible?: MaybeRefOrGetter<boolean>
  onClose?: () => void
}

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ')

function getFocusableElements(container: HTMLElement | null): HTMLElement[] {
  if (!container) return []
  const candidates = Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR))
  return candidates.filter((el) => !el.hasAttribute('disabled') && !el.hidden)
}

export function useModalA11y(options: UseModalA11yOptions): void {
  let previousFocused: HTMLElement | null = null
  let listenerAttached = false

  function isDismissible(): boolean {
    if (options.dismissible === undefined) return true
    return Boolean(toValue(options.dismissible))
  }

  function handleKeydown(event: KeyboardEvent): void {
    if (!toValue(options.open)) return

    if (event.key === 'Escape') {
      if (isDismissible()) {
        event.preventDefault()
        options.onClose?.()
      }
      return
    }

    if (event.key !== 'Tab') return
    const container = options.containerRef.value
    if (!container) return

    const focusables = getFocusableElements(container)
    if (focusables.length === 0) {
      event.preventDefault()
      container.focus()
      return
    }

    const first = focusables[0]
    const last = focusables[focusables.length - 1]
    const active = document.activeElement as HTMLElement | null

    if (event.shiftKey) {
      if (!active || active === first || !container.contains(active)) {
        event.preventDefault()
        last.focus()
      }
    } else if (!active || active === last || !container.contains(active)) {
      event.preventDefault()
      first.focus()
    }
  }

  function attachListener(): void {
    if (listenerAttached || typeof document === 'undefined') return
    document.addEventListener('keydown', handleKeydown)
    listenerAttached = true
  }

  function detachListener(): void {
    if (!listenerAttached || typeof document === 'undefined') return
    document.removeEventListener('keydown', handleKeydown)
    listenerAttached = false
  }

  function restoreFocus(): void {
    const prev = previousFocused
    previousFocused = null
    if (prev && prev.isConnected && typeof prev.focus === 'function') {
      prev.focus()
    }
  }

  watch(
    () => Boolean(toValue(options.open)),
    async (isOpen, wasOpen) => {
      if (isOpen) {
        if (!wasOpen && typeof document !== 'undefined') {
          previousFocused = document.activeElement as HTMLElement | null
        }
        attachListener()
        await nextTick()
        if (!toValue(options.open)) return
        const container = options.containerRef.value
        if (!container) return
        if (!container.contains(document.activeElement)) {
          const focusables = getFocusableElements(container)
          if (focusables.length > 0) {
            focusables[0].focus()
          } else {
            if (!container.hasAttribute('tabindex')) {
              container.setAttribute('tabindex', '-1')
            }
            container.focus()
          }
        }
      } else if (wasOpen) {
        detachListener()
        restoreFocus()
      }
    },
    { immediate: true }
  )

  onUnmounted(() => {
    detachListener()
    if (previousFocused) {
      restoreFocus()
    }
  })
}
