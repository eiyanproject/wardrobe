// An outfit on the canvas, as plain values. Every change returns a new canvas,
// so undoing is keeping the one before.
import type { Item, Outfit, PieceInput } from '../api'
import { placeOf, slotOrder } from './places'

export type Piece = { item: Item; slot: string; x: number; y: number; scale: number; layer: number }
export type Canvas = { pieces: readonly Piece[] }

export const empty: Canvas = { pieces: [] }

const within = (v: number, low: number, high: number) => Math.min(high, Math.max(low, v))
const usual = (slot: string) => {
  const { x, y, layer } = placeOf(slot)
  return { x, y, layer, scale: 1 }
}
const change = (c: Canvas, slot: string, f: (p: Piece) => Partial<Piece>): Canvas => ({
  pieces: c.pieces.map((p) => (p.slot === slot ? { ...p, ...f(p) } : p)),
})
const excludes: Record<string, string[]> = { onepiece: ['top', 'bottom'], top: ['onepiece'], bottom: ['onepiece'] }

/** Puts the item on, in place of what cannot be worn with it. */
export function add(c: Canvas, item: Item): Canvas {
  const { slot } = item
  if (c.pieces.some((p) => p.slot === slot)) return change(c, slot, () => ({ item }))
  const rest = c.pieces.filter((p) => !excludes[slot]?.includes(p.slot))
  const pieces = [...rest, { item, slot, ...usual(slot) }]
  return { pieces: pieces.toSorted((a, b) => slotOrder.indexOf(a.slot) - slotOrder.indexOf(b.slot)) }
}

/** The next (1) or previous (-1) item for this slot, going round. */
export function swap(c: Canvas, slot: string, step: number, candidates: readonly Item[]): Canvas {
  const choices = candidates.filter((i) => i.slot === slot && !i.retired_at)
  const now = choices.findIndex((i) => c.pieces.some((p) => p.item.id === i.id))
  const item = choices[now < 0 ? 0 : (now + step + choices.length) % choices.length]
  return item ? change(c, slot, () => ({ item })) : c
}

export const move = (c: Canvas, slot: string, dx: number, dy: number) =>
  change(c, slot, (p) => ({ x: within(p.x + dx, 0, 1), y: within(p.y + dy, 0, 1) }))

export const resize = (c: Canvas, slot: string, factor: number) => change(c, slot, (p) => ({ scale: within(p.scale * factor, 0.25, 3) }))

/** Moves a piece just in front of (1) or behind (-1) its neighbour. */
export function layer(c: Canvas, slot: string, step: 1 | -1): Canvas {
  const order = c.pieces.toSorted((a, b) => a.layer - b.layer)
  const at = order.findIndex((p) => p.slot === slot)
  const [me, other] = [order[at], order[at + step]]
  if (!me || !other) return c
  if (me.layer === other.layer) { // equals are drawn in order: number them first
    return layer({ pieces: c.pieces.map((p) => ({ ...p, layer: order.indexOf(p) + 1 })) }, slot, step)
  }
  return { pieces: c.pieces.map((p) => (p === me ? { ...p, layer: other.layer } : p === other ? { ...p, layer: me.layer } : p)) }
}

export const remove = (c: Canvas, slot: string): Canvas => ({ pieces: c.pieces.filter((p) => p.slot !== slot) })
export const reset = (c: Canvas, slot: string) => change(c, slot, () => usual(slot))

export const payload = (c: Canvas): PieceInput[] => c.pieces.map(({ item, x, y, scale, layer }) => ({ item_id: item.id, x, y, scale, layer }))

/** The same pieces give the same text, wherever they are. */
export const setOf = (c: Canvas) => c.pieces.map((p) => p.item.id).toSorted((a, b) => a - b).join(',')

export const fromItems = (items: readonly Item[]) => items.reduce<Canvas>(add, empty)

/** A saved outfit as it was arranged, also when a piece has changed type since. */
export const fromOutfit = (o: Outfit): Canvas => ({
  pieces: o.pieces.map(({ item, slot, x, y, scale, layer }) => {
    const u = usual(slot)
    return { item, slot, x: x ?? u.x, y: y ?? u.y, scale: scale ?? u.scale, layer: layer ?? u.layer }
  }),
})

/**
 * Makes it a canvas that can be saved: one piece of each kind. A piece whose
 * type changed gives way to one that did not; dropped are the ones left out.
 */
export function fit(c: Canvas): { canvas: Canvas; dropped: Item[] } {
  const same = (p: Piece) => p.slot === p.item.slot
  const kept = [...c.pieces.filter((p) => !same(p)), ...c.pieces.filter(same)].reduce((to, p) => add(to, p.item), empty)
  const canvas = { pieces: kept.pieces.map((p) => c.pieces.find((q) => q.item.id === p.item.id && same(q)) ?? p) }
  return { canvas, dropped: c.pieces.filter((p) => !canvas.pieces.some((q) => q.item.id === p.item.id)).map((p) => p.item) }
}
