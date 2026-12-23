import { ApiError } from '../api'
import { report } from '../errors'
import { el } from './dom'
import { toast } from './toast'

/**
 * A button for something that is done once: taps while it is busy or after it
 * worked do nothing. It keeps the focus, so it is never really disabled.
 */
export function onceButton(todo: string, done: string, isDone: boolean, work: () => Promise<unknown>, look = 'button') {
  let busy = false
  const button = el('button', { class: look, type: 'button', onclick: () => void tap() })
  const set = (d: boolean) => {
    isDone = d
    button.textContent = d ? done : todo
    if (d) button.setAttribute('aria-disabled', 'true')
    else button.removeAttribute('aria-disabled')
  }
  async function tap() {
    if (busy || isDone) return
    busy = true
    try {
      await work()
      set(true)
    } catch (e) {
      if (!(e instanceof ApiError)) report(e)
      toast(e instanceof ApiError ? e.message : 'Something went wrong. Try again.')
    } finally {
      busy = false
    }
  }
  set(isDone)
  return { button, set }
}
