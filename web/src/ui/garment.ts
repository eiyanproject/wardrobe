import { thumb, type Item, type Lists } from '../api'
import { el } from './dom'

/** The photo, or a piece of cloth in the item's own colours and pattern. */
export function picture(i: Pick<Item, 'colours' | 'pattern' | 'photo_id'>, l: Lists): HTMLElement {
  if (i.photo_id !== null) {
    return el('span', { class: 'picture' }, el('img', { src: thumb(i.photo_id), alt: '', loading: 'lazy', decoding: 'async' }))
  }
  const hex = (id: string | undefined) => l.colours.find((c) => c.id === id)?.hex
  const main = hex(i.colours[0]) ?? '#DDE1DC'
  const light = l.colours.find((c) => c.id === i.colours[0])?.dark ? '#FFFFFF' : '#1B1E1C'
  return el('span', { class: `picture cloth ${i.pattern}`, '--cloth': main, '--thread': hex(i.colours[1]) ?? light })
}

export function styleName(formality: number): string {
  if (formality <= 2) return 'Casual'
  return formality <= 4 ? 'Smart' : 'Formal'
}

export function seasonNames(i: Item, l: Lists): string {
  if (i.seasons.length === 0 || i.seasons.length === l.seasons.length) return 'all year'
  return l.seasons.filter((s) => i.seasons.includes(s.id)).map((s) => s.label.toLowerCase()).join(', ')
}
