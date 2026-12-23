import type { Lists } from '../api'
import { el } from '../ui/dom'
import { shape } from '../ui/garment'
import type { Canvas, Piece } from './model'
import { placeOf } from './places'

/** Where and how big, as the custom properties .piece reads. */
export const spot = (p: Piece): Record<string, string> => ({
  '--x': String(p.x),
  '--y': String(p.y),
  '--h': String(placeOf(p.slot).h * p.scale),
  '--z': String(p.layer),
})

/** An outfit to look at. The names beside it say what it is. */
export const laidOut = (c: Canvas, l: Lists) =>
  el('div', { class: 'canvas', 'aria-hidden': 'true' }, ...c.pieces.map((p) => el('span', { class: 'piece', ...spot(p) }, shape(p.item, l))))
