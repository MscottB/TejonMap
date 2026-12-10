import { createApp } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { installErrorReporter } from './errorReporter'

describe('installErrorReporter', () => {
  it('forwards uncaught errors to the Wails log, truncated and capped per session', () => {
    const logError = vi.fn()
    ;(window as unknown as { runtime: unknown }).runtime = { LogError: logError }
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    const app = createApp({})
    installErrorReporter(app, window)

    window.dispatchEvent(new ErrorEvent('error', { error: new Error('boom') }))
    expect(logError).toHaveBeenCalledTimes(1)
    expect(logError).toHaveBeenLastCalledWith(expect.stringContaining('frontend error: Error: boom'))

    app.config.errorHandler?.(new Error('x'.repeat(5000)), null, 'render')
    const vueReport = String(logError.mock.lastCall?.[0])
    expect(vueReport).toContain('frontend vue(render)')
    expect(vueReport.length).toBe(1000)

    for (let i = 0; i < 100; i++) {
      window.dispatchEvent(new ErrorEvent('error', { message: `loop ${i}` }))
    }
    expect(logError).toHaveBeenCalledTimes(50)

    consoleError.mockRestore()
    delete (window as unknown as { runtime?: unknown }).runtime
  })
})
