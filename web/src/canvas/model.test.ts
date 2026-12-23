import { describe, expect, test } from 'vitest'
import type { Item, Outfit } from '../api'
import { add, empty, fit, fromOutfit, layer, move, payload, remove, reset, resize, swap, type Canvas } from './model'
import { places } from './places'

let next = 1
const item = (slot: string, extra: Partial<Item> = {}) => ({ id: next++, name: slot, slot, retired_at: null, ...extra }) as Item
const of = (...items: Item[]) => items.reduce<Canvas>(add, empty)
const at = (c: Canvas, slot: string) => {
  const p = c.pieces.find((x) => x.slot === slot)
  if (!p) throw new Error(`no ${slot}`)
  return p
}

describe('adding', () => {
  test('a piece gets the usual place of its slot', () => {
    expect(at(of(item('shoes')), 'shoes')).toMatchObject({ x: places.shoes?.x, y: places.shoes?.y, scale: 1 })
  })
  test('a second top takes the place of the first', () => {
    const [a, b] = [item('top'), item('top')]
    const c = add(move(of(a), 'top', 0.1, 0), b)
    expect(c.pieces).toHaveLength(1)
    expect(at(c, 'top').item.id).toBe(b.id)
    expect(at(c, 'top').x).toBeCloseTo((places.top?.x ?? 0) + 0.1)
  })
  test('a one-piece replaces top and bottom, and the reverse', () => {
    const dressed = of(item('top'), item('bottom'), item('shoes'), item('onepiece'))
    expect(dressed.pieces.map((p) => p.slot)).toEqual(['onepiece', 'shoes'])
    expect(add(dressed, item('bottom')).pieces.map((p) => p.slot)).toEqual(['bottom', 'shoes'])
  })
  test('the canvas it came from does not change', () => {
    const c = of(item('top'))
    add(move(c, 'top', 0.2, 0.2), item('bag'))
    expect(c.pieces).toHaveLength(1)
    expect(at(c, 'top').x).toBe(places.top?.x)
  })
})

describe('swapping', () => {
  const tops = [item('top'), item('top', { retired_at: '2026-01-01' }), item('top'), item('bottom'), item('top')]
  const ids = (c: Canvas, step: number, n: number) => {
    const seen: number[] = []
    for (let i = 0; i < n; i++) seen.push(at((c = swap(c, 'top', step, tops)), 'top').item.id)
    return seen
  }
  const [a, , b, , d] = tops as [Item, Item, Item, Item, Item]
  test('goes round and skips retired items and other slots', () => {
    expect(ids(of(a), 1, 3)).toEqual([b.id, d.id, a.id])
    expect(ids(of(a), -1, 3)).toEqual([d.id, b.id, a.id])
  })
  test('a piece that is not a choice any more gives way to the first', () => {
    expect(ids(of(item('top', { retired_at: '2026-01-01' })), 1, 1)).toEqual([a.id])
  })
  test('with nothing else to choose it stays', () => {
    const only = item('top')
    expect(at(swap(of(only), 'top', 1, [only]), 'top').item.id).toBe(only.id)
    expect(at(swap(of(only), 'top', 1, []), 'top').item.id).toBe(only.id)
  })
})

describe('arranging', () => {
  test('no move takes the centre off the canvas', () => {
    const c = of(item('top'))
    expect(at(move(c, 'top', 9, 9), 'top')).toMatchObject({ x: 1, y: 1 })
    expect(at(move(c, 'top', -9, -9), 'top')).toMatchObject({ x: 0, y: 0 })
  })
  test('the size has limits', () => {
    const c = of(item('top'))
    expect(at(resize(c, 'top', 100), 'top').scale).toBe(3)
    expect(at(resize(c, 'top', 0.001), 'top').scale).toBe(0.25)
  })
  test('one step in layers passes exactly the next piece', () => {
    const order = (c: Canvas) => c.pieces.toSorted((x, y) => x.layer - y.layer).map((p) => p.slot)
    const c = of(item('top'), item('bottom'), item('outerwear'), item('shoes'))
    const start = order(c)
    expect(start).toEqual(['outerwear', 'bottom', 'top', 'shoes'])
    expect(order(layer(c, 'outerwear', 1))).toEqual(['bottom', 'outerwear', 'top', 'shoes'])
    expect(order(layer(c, 'outerwear', -1))).toEqual(start)
    expect(order(layer(c, 'shoes', 1))).toEqual(start)
  })
  test('reset puts it back, remove takes it off', () => {
    const c = resize(move(of(item('top'), item('bag')), 'top', 0.3, 0.3), 'top', 2)
    expect(at(reset(c, 'top'), 'top')).toMatchObject({ x: places.top?.x, y: places.top?.y, scale: 1 })
    expect(remove(c, 'top').pieces.map((p) => p.slot)).toEqual(['bag'])
  })
  test('what is sent has no item details', () => {
    const bag = item('bag')
    expect(payload(of(bag))).toEqual([{ item_id: bag.id, x: places.bag?.x, y: places.bag?.y, scale: 1, layer: expect.any(Number) }])
  })
})

describe('a saved outfit whose clothes changed type', () => {
  const place = { x: 0.3, y: 0.4, scale: 1.5, layer: 2 }
  const [coat, shirt] = [item('outerwear', { name: 'Coat' }), item('outerwear', { name: 'Shirt' })] // the shirt was a top
  const outfit = { pieces: [{ item_id: shirt.id, slot: 'top', item: shirt, ...place }, { item_id: coat.id, slot: 'outerwear', item: coat, ...place }] } as unknown as Outfit

  test('it is shown with every piece', () => expect(fromOutfit(outfit).pieces).toHaveLength(2))
  test('on the canvas the changed piece gives way, and is named', () => {
    const { canvas, dropped } = fit(fromOutfit(outfit))
    expect(canvas.pieces).toMatchObject([{ item: { name: 'Coat' }, ...place }])
    expect(dropped.map((i) => i.name)).toEqual(['Shirt'])
  })
  test('a changed piece with room gets the usual place of its new kind', () => {
    const { canvas, dropped } = fit({ pieces: fromOutfit(outfit).pieces.slice(0, 1) })
    expect(at(canvas, 'outerwear')).toMatchObject({ x: places.outerwear?.x, scale: 1 })
    expect(dropped).toEqual([])
  })
})
