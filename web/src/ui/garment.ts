import { full, thumb, type Item, type Lists } from '../api'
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

/** Width by height, and an outline to cut the cloth to. */
const cuts: Record<string, [number, string]> = {
  top: [1.1, '35% 2%, 43% 7%, 57% 7%, 65% 2%, 80% 8%, 100% 40%, 85% 50%, 77% 38%, 77% 99%, 23% 99%, 23% 38%, 15% 50%, 0% 40%, 20% 8%'],
  bottom: [0.55, '10% 0%, 90% 0%, 92% 7%, 100% 100%, 62% 100%, 50% 32%, 38% 100%, 0% 100%, 8% 7%'],
  onepiece: [0.52, '28% 0%, 36% 0%, 42% 9%, 58% 9%, 64% 0%, 72% 0%, 76% 16%, 70% 38%, 100% 100%, 0% 100%, 30% 38%, 24% 16%'],
  outerwear: [0.85, '36% 0%, 50% 24%, 64% 0%, 82% 6%, 100% 68%, 86% 72%, 78% 40%, 80% 100%, 51.5% 100%, 51.5% 30%, 48.5% 30%, 48.5% 100%, 20% 100%, 22% 40%, 14% 72%, 0% 68%, 18% 6%'],
  shoes: [2.1, '2% 12%, 26% 4%, 44% 34%, 72% 50%, 95% 60%, 100% 78%, 100% 96%, 0% 96%'],
  belt: [6, '0% 20%, 86% 20%, 86% 0%, 100% 0%, 100% 100%, 86% 100%, 86% 80%, 0% 80%'],
  bag: [1, '30% 32%, 34% 6%, 66% 6%, 70% 32%, 94% 32%, 100% 100%, 0% 100%, 6% 32%, 38% 32%, 62% 32%, 60% 15%, 40% 15%, 38% 32%'],
  hat: [1.9, '26% 12%, 40% 2%, 60% 2%, 74% 12%, 78% 66%, 100% 78%, 96% 96%, 4% 96%, 0% 78%, 22% 66%'],
  tie: [0.28, '26% 0%, 74% 0%, 66% 13%, 100% 84%, 50% 100%, 0% 84%, 34% 13%'],
  scarf: [0.55, '0% 0%, 100% 0%, 100% 16%, 62% 20%, 70% 100%, 28% 100%, 36% 20%, 0% 16%'],
}

/** The picture without background, if there is one and it is wanted. */
export const canvasCut = (i: Pick<Item, 'cutout_id' | 'plain_photo'>) => (i.plain_photo ? null : i.cutout_id)

/** The item without a frame, for the canvas. */
export function shape(i: Item, l: Lists, large = false): HTMLElement {
  const cut = canvasCut(i)
  if (cut !== null) return el('img', { class: 'cut', src: full(cut), alt: '', draggable: 'false', decoding: 'async' }) // small already
  const id = i.photo_id
  if (id !== null) return el('img', { src: (large ? full : thumb)(id), alt: '', draggable: 'false', decoding: 'async' })
  const cloth = picture(i, l)
  cloth.classList.remove('picture')
  const [ratio, outline] = cuts[i.slot] ?? [1, '0 0, 100% 0, 100% 100%, 0 100%']
  cloth.style.setProperty('--ratio', String(ratio))
  cloth.style.setProperty('--shape', `polygon(${outline})`)
  return cloth
}
