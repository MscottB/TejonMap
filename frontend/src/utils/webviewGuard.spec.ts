import { describe, expect, it } from 'vitest'
import { installWebViewInputGuards } from './webviewGuard'

describe('installWebViewInputGuards', () => {
  it('prevents native drag events and middle-click autoscroll while preserving left/right clicks', () => {
    const cleanup = installWebViewInputGuards(window)
    try {
      for (const type of ['dragstart', 'dragover', 'drop'] as const) {
        const evt = new Event(type, { cancelable: true })
        window.dispatchEvent(evt)
        expect(evt.defaultPrevented).toBe(true)
      }

      const middle = new MouseEvent('mousedown', { button: 1, cancelable: true })
      window.dispatchEvent(middle)
      expect(middle.defaultPrevented).toBe(true)

      const left = new MouseEvent('mousedown', { button: 0, cancelable: true })
      window.dispatchEvent(left)
      expect(left.defaultPrevented).toBe(false)

      const right = new MouseEvent('mousedown', { button: 2, cancelable: true })
      window.dispatchEvent(right)
      expect(right.defaultPrevented).toBe(false)
    } finally {
      cleanup()
    }

    const afterCleanup = new Event('dragstart', { cancelable: true })
    window.dispatchEvent(afterCleanup)
    expect(afterCleanup.defaultPrevented).toBe(false)
  })
})
