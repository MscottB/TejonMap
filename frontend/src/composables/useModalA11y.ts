import { nextTick, onActivated, onDeactivated, onUnmounted, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'

export interface UseModalA11yOptions {
  open: MaybeRefOrGetter<boolean>
  containerRef: Ref<HTMLElement | null>
  dismissible?: MaybeRefOrGetter<boolean>
  onClose?: () => void
}

interface ModalStackEntry {
  containerRef: Ref<HTMLElement | null>
  isOpen: () => boolean
  isDismissible: () => boolean
  onClose?: () => void
  previousFocused: HTMLElement | null
}

const openModalStack: ModalStackEntry[] = []
let sharedListenerAttached = false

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

function handleSharedKeydown(event: KeyboardEvent): void {
  const top = openModalStack[openModalStack.length - 1]
  if (!top || !top.isOpen()) return

  if (event.key === 'Escape') {
    if (top.isDismissible()) {
      event.preventDefault()
      top.onClose?.()
    }
    return
  }

  if (event.key !== 'Tab') return
  const container = top.containerRef.value
  if (!container) return

  const focusables = getFocusableElements(container)
  if (focusables.length === 0) {
    event.preventDefault()
    container.focus()
    return
  }

  const first = focusables[0]
  const last = focusables[focusables.length - 1]
  if (!first || !last) return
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

function syncSharedListener(): void {
  if (typeof document === 'undefined') return
  if (openModalStack.length > 0 && !sharedListenerAttached) {
    document.addEventListener('keydown', handleSharedKeydown)
    sharedListenerAttached = true
  } else if (openModalStack.length === 0 && sharedListenerAttached) {
    document.removeEventListener('keydown', handleSharedKeydown)
    sharedListenerAttached = false
  }
}

function restoreFocus(entry: ModalStackEntry): void {
  const prev = entry.previousFocused
  entry.previousFocused = null
  if (prev && prev.isConnected && typeof prev.focus === 'function') {
    prev.focus()
  }
}

export function useModalA11y(options: UseModalA11yOptions): void {
  const entry: ModalStackEntry = {
    containerRef: options.containerRef,
    isOpen: () => Boolean(toValue(options.open)),
    isDismissible: () => (options.dismissible === undefined ? true : Boolean(toValue(options.dismissible))),
    onClose: options.onClose,
    previousFocused: null,
  }

  function pushToStack(): void {
    const idx = openModalStack.indexOf(entry)
    if (idx >= 0) openModalStack.splice(idx, 1)
    if (typeof document !== 'undefined') {
      entry.previousFocused = document.activeElement as HTMLElement | null
    }
    openModalStack.push(entry)
    syncSharedListener()
  }

  function popFromStack(): void {
    const idx = openModalStack.indexOf(entry)
    if (idx < 0) return
    const wasTop = idx === openModalStack.length - 1
    openModalStack.splice(idx, 1)
    syncSharedListener()
    if (wasTop) {
      restoreFocus(entry)
    } else {
      entry.previousFocused = null
    }
  }

  async function activateAndFocus(): Promise<void> {
    if (!openModalStack.includes(entry)) {
      pushToStack()
    }
    await nextTick()
    if (!entry.isOpen()) return
    if (openModalStack[openModalStack.length - 1] !== entry) return
    const container = options.containerRef.value
    if (!container) return
    const focusables = getFocusableElements(container)
    const target = focusables[0] ?? container
    if (target && typeof target.focus === 'function') {
      target.focus()
    }
  }

  watch(
    () => Boolean(toValue(options.open)),
    async (isOpen, wasOpen) => {
      if (isOpen) {
        if (!wasOpen || !openModalStack.includes(entry)) {
          pushToStack()
        }
        await activateAndFocus()
      } else if (wasOpen) {
        popFromStack()
      }
    },
    { immediate: true }
  )

  onActivated(() => {
    if (entry.isOpen()) {
      void activateAndFocus()
    }
  })

  onDeactivated(() => {
    popFromStack()
  })

  onUnmounted(() => {
    popFromStack()
  })
}

export function resetModalStackForTests(): void {
  openModalStack.splice(0, openModalStack.length)
  syncSharedListener()
}
