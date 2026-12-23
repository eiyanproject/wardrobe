import { ApiError } from './api'
import { report, timing } from './errors'
import { el } from './ui/dom'

export type Params = Record<string, string>
/** A screen returns what goes in <main>. signal ends when the person leaves. */
export type Screen = (params: Params, signal: AbortSignal) => Promise<Node>

type Route = { pattern: string; title: string; screen: Screen }
const routes: Route[] = []

export const route = (pattern: string, title: string, screen: Screen) => routes.push({ pattern, title, screen })

export function match(pattern: string, path: string): Params | null {
  const parts = (s: string) => s.split('/').filter(Boolean)
  const want = parts(pattern)
  const have = parts(path)
  if (want.length !== have.length) return null
  const params: Params = {}
  for (const [i, w] of want.entries()) {
    const h = have[i] ?? ''
    if (w.startsWith(':')) params[w.slice(1)] = decodeURIComponent(h)
    else if (w !== h) return null
  }
  return params
}

/** The address as a template, for reports: /items/:id, never /items/3. */
export const currentPage = () => routes.find((r) => match(r.pattern, location.pathname))?.pattern ?? 'other'

let main: HTMLElement
let leave = new AbortController()

/** Goes to a page of this app. replace: Back skips the page being left. */
export function go(path: string, replace = false) {
  history.replaceState({ ...history.state, y: scrollY }, '')
  if (replace) history.replaceState(history.state, '', path)
  else history.pushState({ inside: true }, '', path)
  void show(performance.now())
}

/** Returns to the page the person came from, or to path if there is none. */
export function back(path: string) {
  if ((history.state as { inside?: boolean } | null)?.inside) history.back()
  else go(path, true)
}

async function show(start: number) {
  leave.abort()
  leave = new AbortController()
  const { signal } = leave
  const found = routes.map((r) => ({ r, params: match(r.pattern, location.pathname) })).find((x) => x.params)
  for (const a of document.querySelectorAll<HTMLAnchorElement>('nav a')) {
    if (a.pathname === location.pathname) a.setAttribute('aria-current', 'page')
    else a.removeAttribute('aria-current')
  }
  let content: Node
  try {
    content = found
      ? await found.r.screen(found.params ?? {}, signal)
      : el('section', { class: 'notice' }, el('h1', {}, 'There is no page here'), el('a', { class: 'button', href: '/wardrobe' }, 'Go to the wardrobe'))
  } catch (e) {
    if (signal.aborted) return
    if (!(e instanceof ApiError)) report(e)
    content = failed(e)
  }
  if (signal.aborted) return // a newer page is on its way
  document.title = found && found.r.title !== 'Wardrobe' ? `${found.r.title} - Wardrobe` : 'Wardrobe'
  main.replaceChildren(content)
  if (start > 0) main.focus({ preventScroll: true }) // tells a screen reader the page changed
  scrollTo(0, (history.state as { y?: number } | null)?.y ?? 0)
  if (found) timing(found.r.pattern, performance.now() - start)
}

function failed(e: unknown): Node {
  const api = e instanceof ApiError ? e : undefined
  return el(
    'section',
    { class: 'notice', role: 'alert' },
    el('h1', {}, 'This page did not load'),
    el('p', {}, api?.message ?? 'Something went wrong. Try again.'),
    api?.requestId ? el('p', { class: 'quiet' }, `Error number ${api.requestId}`) : null,
    el('button', { class: 'button', type: 'button', onclick: () => void show(performance.now()) }, 'Try again'),
  )
}

export function start(into: HTMLElement) {
  main = into
  history.scrollRestoration = 'manual'
  addEventListener('popstate', () => void show(performance.now()))
  document.addEventListener('click', (e) => {
    const a = e.target instanceof Element ? e.target.closest('a') : null
    if (!a || a.origin !== location.origin || a.target || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    go(a.pathname + a.search)
  })
  void show(0)
}
