import type { App } from 'vue'

// Forwards uncaught frontend errors to the backend diagnostic log (tejonmap.log) through the
// Wails runtime, so a field report leaves a trace even when nobody had DevTools open.
const MAX_REPORTS = 50 // per session: an error inside a render loop must not flood the log
const MAX_LENGTH = 1000

type RuntimeWindow = Window & { runtime?: { LogError?: (message: string) => void } }

export function installErrorReporter(app: Pick<App, 'config'>, target: Window = window): void {
  let sent = 0
  const report = (kind: string, err: unknown): void => {
    if (sent >= MAX_REPORTS) return
    sent++
    const detail = err instanceof Error ? (err.stack ?? err.message) : String(err)
    ;(target as RuntimeWindow).runtime?.LogError?.(`frontend ${kind}: ${detail}`.slice(0, MAX_LENGTH))
  }

  app.config.errorHandler = (err, _instance, info) => {
    report(`vue(${info})`, err)
    console.error(err) // setting a handler silences Vue's own console output
  }
  target.addEventListener('error', (evt) => report('error', evt.error ?? evt.message))
  target.addEventListener('unhandledrejection', (evt) => report('unhandledrejection', evt.reason))
}
