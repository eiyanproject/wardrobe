import { el } from './dom'

const box = el('div', { class: 'toast', role: 'status' })
let timer: ReturnType<typeof setTimeout> | undefined

/** Says what just happened. It outlives the page it was called from. */
export function toast(text: string) {
  if (!box.isConnected) document.body.append(box)
  clearTimeout(timer)
  box.textContent = text
  timer = setTimeout(() => (box.textContent = ''), 5000)
}

export function readyToasts() {
  document.body.append(box) // a live region must exist before it speaks
}
