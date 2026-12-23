// Errors and page timings go to the server, which passes errors on to
// GlitchTip. A report that fails is dropped: it must never cause another.
import { currentPage } from './router'

let left = 10 // per visit, so a loop cannot flood the server

function send(body: object) {
  void fetch('/api/v1/telemetry', { method: 'POST', body: JSON.stringify(body), keepalive: true }).catch(() => undefined)
}

export function report(e: unknown) {
  if (left-- <= 0 || (e instanceof DOMException && e.name === 'AbortError')) return
  const err = e instanceof Error ? e : new Error(String(e))
  send({ type: 'error', message: err.message.slice(0, 500), stack: (err.stack ?? '').slice(0, 6000), page: currentPage() })
}

export const timing = (page: string, ms: number) => send({ type: 'timing', page, ms: Math.round(ms) })

export function watch() {
  addEventListener('error', (e) => report(e.error ?? e.message))
  addEventListener('unhandledrejection', (e) => report(e.reason))
}
