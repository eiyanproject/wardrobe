import { status, type ErrorRow } from '../api'
import type { Screen } from '../router'
import { el } from '../ui/dom'

function age(seconds: number): string {
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min`
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} h`
  return `${Math.floor(seconds / 86400)} days`
}

const taggers: Record<string, string> = { not_set_up: 'Not set up', ok: 'Working', degraded: 'Not answering' }

const row = (e: ErrorRow) =>
  el(
    'li',
    {},
    el('p', {}, e.message),
    el('p', { class: 'quiet' }, `${new Date(e.at).toLocaleString()} on ${e.route || 'no page'}, error number ${e.request_id || 'none'}`),
  )

export const statusPage: Screen = async (_params, signal) => {
  const { summary, errors } = await status(signal)
  const facts: [string, string][] = [
    ['Version', summary.version],
    ['Running for', age(summary.uptime_s)],
    ['Clothes', String(summary.items)],
    ['Photos', `${Math.round(summary.photo_bytes / 1e6)} MB`],
    ['Automatic tags', taggers[summary.tagger] ?? summary.tagger],
    ['Photos to look at', String(summary.queue.queued + summary.queue.running)],
    ['Photos not read', String(summary.queue.failed)],
    ['Errors in 24 hours', String(summary.errors_24h)],
  ]
  return el(
    'div',
    { class: 'status' },
    el('h1', {}, 'Status'),
    el('dl', {}, ...facts.map(([k, v]) => el('div', {}, el('dt', {}, k), el('dd', {}, v)))),
    el('h2', {}, 'Recent errors'),
    errors.length > 0 ? el('ul', { class: 'errors', 'aria-label': 'Recent errors' }, ...errors.map(row)) : el('p', { class: 'quiet' }, 'None.'),
  )
}
