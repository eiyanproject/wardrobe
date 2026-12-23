import { ApiError, deleteOutfit, lists, outfits, updateOutfit, wear, type Lists, type Outfit } from '../api'
import { fromOutfit } from '../canvas/model'
import { laidOut } from '../canvas/view'
import type { Screen } from '../router'
import { ask, askText } from '../ui/dialog'
import { el, plural } from '../ui/dom'
import { onceButton } from '../ui/once'
import { toast } from '../ui/toast'
import { when } from '../ui/when'

export const outfitsPage: Screen = async (_params, signal) => {
  const [l, { outfits: list, today }] = await Promise.all([lists(), outfits(signal)])
  const heading = el('h1', { tabindex: '-1' }, 'Outfits')
  const count = el('p', { class: 'quiet' })
  const results = el('div')

  /** Runs a change; false when it failed, and then says why. */
  async function tried(work: () => Promise<unknown>): Promise<boolean> {
    try {
      await work()
      return true
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      toast(e.message)
      return false
    }
  }

  function card(o: Outfit, l: Lists) {
    const name = el('h2', {}, o.name)
    const worn = el('p', { class: 'quiet' }, o.last_worn ? `Last worn ${when(o.last_worn, today)}` : 'Not worn yet')
    const wearing = onceButton('Wear this', 'Worn today', o.last_worn === today, async () => {
      await wear({ outfit_id: o.id })
      worn.textContent = 'Last worn today'
    })
    const unseen = [0, 1, 2].map(() => el('span', { class: 'unseen' }, ` ${o.name}`))
    const rename = async () => {
      const text = await askText('Rename this outfit', 'Name', o.name, 'Rename')
      if (text === null) return
      await tried(async () => {
        o.name = (await updateOutfit(o.id, { name: text })).name
        name.textContent = o.name
        for (const u of unseen) u.textContent = ` ${o.name}`
      })
    }
    const remove = async () => {
      if (!(await ask(`Delete ${o.name}?`, 'The clothes stay in your wardrobe, and so does the record of when you wore them.', 'Delete', 'Keep it'))) return
      if (!(await tried(() => deleteOutfit(o.id)))) return
      list.splice(list.indexOf(o), 1)
      draw()
      heading.focus()
      toast(`Deleted ${o.name}`)
    }
    return el(
      'li',
      { class: 'outfit' },
      laidOut(fromOutfit(o), l),
      name,
      el('p', { class: 'quiet' }, o.pieces.map((p) => p.item.name).join(', ')),
      worn,
      el(
        'div',
        { class: 'row' },
        wearing.button,
        el('a', { class: 'button plain', href: `/canvas/${o.id}` }, 'Edit', unseen[0]),
        el('button', { class: 'button plain', type: 'button', onclick: () => void rename() }, 'Rename', unseen[1]),
        el('button', { class: 'button plain danger-text', type: 'button', onclick: () => void remove() }, 'Delete', unseen[2]),
      ),
    )
  }

  function draw() {
    count.textContent = list.length > 0 ? plural(list.length, 'outfit') : ''
    results.replaceChildren(
      list.length > 0
        ? el('ul', { class: 'outfits', 'aria-label': 'Outfits' }, ...list.map((o) => card(o, l)))
        : el(
            'section',
            { class: 'notice' },
            el('h2', {}, 'No outfits yet'),
            el('p', {}, 'Save one from Today, or put your own together on the canvas.'),
            el('a', { class: 'button', href: '/canvas' }, 'Open the canvas'),
          ),
    )
  }
  draw()
  return el('div', { class: 'today' }, el('header', { class: 'head' }, heading, count, el('a', { class: 'button plain end', href: '/canvas' }, 'New outfit')), results)
}
