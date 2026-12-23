import { ApiError, check, getOutfit, items as allItems, lists, saveOutfit, updateOutfit, wear, type Item, type Lists, type Outfit, type Source } from '../api'
import { add, fit, fromItems, fromOutfit, layer, move, payload, remove, reset, resize, setOf, swap, type Canvas, type Piece } from '../canvas/model'
import { spot } from '../canvas/view'
import { report } from '../errors'
import { lastMoment } from '../moment'
import { askBeforeLeaving, go, type Screen } from '../router'
import { ask } from '../ui/dialog'
import { el } from '../ui/dom'
import { picture, shape } from '../ui/garment'
import { onceButton } from '../ui/once'
import { toast } from '../ui/toast'

const undoMost = 20
const step = 0.01
const bigStep = 0.05

function editor(l: Lists, clothes: Item[], outfit: Outfit | null, start: Canvas, dropped: Item[], startSource: Source, signal: AbortSignal): Node {
  let now = start
  let chosen = start.pieces[0]?.slot ?? '' // the slot the arrows and buttons act on
  const past: Canvas[] = []
  const slotName = (slot: string) => (l.slots.find((s) => s.id === slot)?.label ?? slot).toLowerCase()
  const at = (slot: string) => now.pieces.find((p) => p.slot === slot)

  // --- the canvas ---
  const hint = el('p', { class: 'hint' }, 'Pick a piece to start')
  const arrow = (dir: 1 | -1, sign: string) => el('button', { class: 'arrow', type: 'button', onclick: () => change(swap(now, chosen, dir, clothes)) }, sign)
  const previous = arrow(-1, '\u2039')
  const next = arrow(1, '\u203a')
  const arrows = el('div', { class: 'arrows' }, previous, next)
  const board = el('div', { class: 'canvas', role: 'group', 'aria-label': 'Canvas' }, hint, arrows)
  const nodes = new Map<string, { node: HTMLButtonElement; item: number }>()

  function draw() {
    for (const [slot, { node }] of nodes) {
      if (at(slot)) continue
      node.remove()
      nodes.delete(slot)
    }
    if (!at(chosen)) chosen = now.pieces[0]?.slot ?? ''
    for (const [n, p] of now.pieces.entries()) {
      let known = nodes.get(p.slot)
      if (!known) {
        known = { node: pieceButton(p.slot), item: 0 }
        nodes.set(p.slot, known)
      }
      if (known.item !== p.item.id) {
        known.item = p.item.id
        known.node.replaceChildren(shape(p.item, l, true))
        known.node.setAttribute('aria-label', `${p.item.name}, ${slotName(p.slot)}`)
      }
      for (const [k, v] of Object.entries(spot(p))) known.node.style.setProperty(k, v)
      known.node.setAttribute('aria-pressed', String(p.slot === chosen))
      if (board.children[n] !== known.node) board.insertBefore(known.node, board.children[n] ?? null)
    }
    const p = at(chosen)
    hint.hidden = p !== undefined
    arrows.hidden = p === undefined
    tools.hidden = p === undefined
    if (p) {
      arrows.style.setProperty('--y', String(Math.min(0.92, Math.max(0.08, p.y))))
      previous.setAttribute('aria-label', `Previous ${slotName(p.slot)}`)
      next.setAttribute('aria-label', `Next ${slotName(p.slot)}`)
      toolsFor.textContent = p.item.name
    }
    off(undo, past.length === 0)
    drawSide()
    wearing.set(worn === setOf(now) && worn !== '')
  }

  const off = (b: HTMLElement, yes: boolean) => (yes ? b.setAttribute('aria-disabled', 'true') : b.removeAttribute('aria-disabled'))

  /** Every change comes through here: it can be undone and is judged again. */
  function change(to: Canvas, from = now) {
    if (JSON.stringify(payload(to)) !== JSON.stringify(payload(from))) {
      past.push(from)
      if (past.length > undoMost) past.shift()
    }
    now = to
    problem.textContent = ''
    draw()
    void advise()
  }

  function pieceButton(slot: string) {
    const node = el('button', { class: 'piece', type: 'button', 'aria-describedby': 'keys', onclick: () => choose(slot), onkeydown: (e: KeyboardEvent) => key(e, slot), onpointerdown: (e: PointerEvent) => drag(e, slot, node) })
    return node
  }

  function choose(slot: string) {
    chosen = slot
    kind.value = slot
    draw()
  }

  function takeOff(slot: string) {
    const n = now.pieces.findIndex((p) => p.slot === slot)
    const neighbour = now.pieces[n + 1] ?? now.pieces[n - 1]
    if (neighbour) chosen = neighbour.slot
    change(remove(now, slot))
    ;(neighbour ? nodes.get(neighbour.slot)?.node : kind)?.focus()
  }

  function key(e: KeyboardEvent, slot: string) {
    if (e.ctrlKey || e.metaKey || e.altKey) return
    const d = e.shiftKey ? bigStep : step
    const acts: Record<string, () => void> = {
      ArrowLeft: () => change(move(now, slot, -d, 0)),
      ArrowRight: () => change(move(now, slot, d, 0)),
      ArrowUp: () => change(move(now, slot, 0, -d)),
      ArrowDown: () => change(move(now, slot, 0, d)),
      '+': () => change(resize(now, slot, 1.1)),
      '=': () => change(resize(now, slot, 1.1)),
      '-': () => change(resize(now, slot, 1 / 1.1)),
      '[': () => change(layer(now, slot, -1)),
      ']': () => change(layer(now, slot, 1)),
      Delete: () => takeOff(slot),
      Backspace: () => takeOff(slot),
    }
    const act = acts[e.key]
    if (!act) return
    e.preventDefault()
    chosen = slot
    act()
  }

  function drag(e: PointerEvent, slot: string, node: HTMLElement) {
    if (e.button !== 0 || !e.isPrimary) return
    const from = now
    const box = board.getBoundingClientRect()
    let moving = false
    const stop = new AbortController()
    const listen = <K extends 'pointermove' | 'pointerup' | 'pointercancel'>(type: K, f: (m: PointerEvent) => void) => node.addEventListener(type, f, { signal: stop.signal })
    node.setPointerCapture(e.pointerId)
    listen('pointermove', (m) => {
      const [dx, dy] = [m.clientX - e.clientX, m.clientY - e.clientY]
      if (!moving && Math.hypot(dx, dy) < 5) return // a tap, not a drag
      moving = true
      chosen = slot
      now = move(from, slot, dx / box.width, dy / box.height)
      draw()
    })
    listen('pointerup', () => {
      stop.abort()
      if (moving) change(now, from)
    })
    listen('pointercancel', () => {
      stop.abort()
      now = from
      draw()
    })
  }

  // --- buttons for the same things ---
  const tool = (label: string, f: (slot: string) => Canvas) => el('button', { class: 'button plain', type: 'button', onclick: () => change(f(chosen)) }, label)
  const toolsFor = el('strong')
  const tools = el(
    'div',
    { class: 'tools' },
    el('div', { class: 'row between' }, toolsFor, el('button', { class: 'button plain', type: 'button', onclick: () => takeOff(chosen) }, 'Take off')),
    el(
      'details',
      {},
      el('summary', {}, 'Move and resize'),
      el('div', { class: 'row' },
        tool('Left', (s) => move(now, s, -bigStep, 0)), tool('Right', (s) => move(now, s, bigStep, 0)),
        tool('Up', (s) => move(now, s, 0, -bigStep)), tool('Down', (s) => move(now, s, 0, bigStep)),
        tool('Bigger', (s) => resize(now, s, 1.1)), tool('Smaller', (s) => resize(now, s, 1 / 1.1)),
        tool('Forward', (s) => layer(now, s, 1)), tool('Back', (s) => layer(now, s, -1)),
        tool('Usual place', (s) => reset(now, s))),
      el('p', { class: 'quiet', id: 'keys' }, 'With a keyboard: arrows move, Shift for bigger steps, + and - resize, [ and ] change what is in front, Delete takes it off.'),
    ),
  )

  // --- the clothes beside it ---
  const kind = el('select', { id: 'kind', onchange: () => drawSide() }, el('option', { value: '' }, 'All'), ...l.slots.map((s) => el('option', { value: s.id }, s.label)))
  const colour = el('select', { id: 'colour', onchange: () => drawSide() }, el('option', { value: '' }, 'Any'), ...l.colours.map((c) => el('option', { value: c.id }, c.label)))
  const choices = el('ul', { class: 'choices-strip' })
  const none = el('p', { class: 'quiet' }, 'Nothing like that in the wardrobe.')
  const buttons = new Map(clothes.map((i) => [i.id, el('li', {}, el('button', { type: 'button', class: 'mini', 'aria-pressed': 'false', onclick: () => toggle(i) }, picture(i, l), el('span', {}, i.name)))]))

  function toggle(i: Item) {
    const on = at(i.slot)?.item.id === i.id
    if (!on) chosen = i.slot
    change(on ? remove(now, i.slot) : add(now, i))
  }

  let listed = '-'
  function drawSide() {
    const filter = `${kind.value} ${colour.value}`
    if (filter !== listed) { // only then, so a tapped button keeps the focus
      listed = filter
      const show = clothes.filter((i) => (!kind.value || i.slot === kind.value) && (!colour.value || i.colours.includes(colour.value)))
      choices.replaceChildren(...show.flatMap((i) => buttons.get(i.id) ?? []))
      none.hidden = show.length > 0
    }
    for (const i of clothes) buttons.get(i.id)?.firstElementChild?.setAttribute('aria-pressed', String(at(i.slot)?.item.id === i.id))
  }

  // --- advice ---
  const advice = el('p', { class: 'advice', role: 'status' })
  const moment = lastMoment()
  let judged = ''
  async function advise() {
    const set = setOf(now)
    if (set === judged) return
    judged = set
    if (set === '') {
      advice.textContent = ''
      return
    }
    const style = l.styles.find((s) => s.id === moment.style)?.label.toLowerCase() ?? ''
    const occasion = moment.occasion === 'everyday' ? 'every day' : (l.occasions.find((o) => o.id === moment.occasion)?.label.toLowerCase() ?? '')
    let text = ''
    try {
      text = `For ${occasion}, ${style}: ${(await check(now.pieces.map((p) => p.item.id), moment, signal)).reasons.join('. ')}.`
    } catch (e) {
      if (signal.aborted) return
      if (!(e instanceof ApiError)) report(e)
      if (set === judged) judged = '' // ask again after the next change
    }
    if (set === setOf(now)) advice.textContent = text
  }

  // --- saving, wearing, leaving ---
  const problem = el('p', { class: 'problem', role: 'alert' })
  const name = el('input', { id: 'name', type: 'text', maxlength: 80, value: outfit?.name ?? '', placeholder: 'Optional', autocomplete: 'off' })
  const undo = el('button', { class: 'button plain', type: 'button', onclick: () => {
    const before = past.pop()
    if (!before) return
    now = before
    draw()
    void advise()
  } }, 'Undo')
  const save = el('button', { class: 'button', type: 'submit' }, 'Save')
  const source = (): Source => (startSource === 'suggested' && setOf(now) === setOf(start) ? 'suggested' : 'picked')

  let worn = '' // the pieces that were worn from here
  const wearing = onceButton('Wear this', 'Worn today', false, async () => {
    if (now.pieces.length === 0) throw new ApiError('invalid', 'Add a piece first.')
    const set = setOf(now)
    await wear(outfit && set === setOf(start) ? { outfit_id: outfit.id } : { item_ids: now.pieces.map((p: Piece) => p.item.id), source: source() })
    worn = set
    return set === setOf(now) // swapped meanwhile: those were not worn
  }, 'button plain')

  const state = () => JSON.stringify([payload(now), name.value.trim()])
  const saved = state()
  askBeforeLeaving(async () => state() === saved || ask('Leave without saving?', 'Your changes to this outfit are lost.', 'Leave', 'Stay'), () => state() !== saved)

  let saving = false
  async function submit() {
    if (saving) return
    problem.textContent = ''
    if (now.pieces.length === 0) {
      problem.textContent = 'Add a piece first.'
      return
    }
    saving = true
    save.textContent = 'Saving'
    page.inert = true // a change now would be lost
    try {
      const o = { name: name.value, pieces: payload(now) }
      const done = outfit ? await updateOutfit(outfit.id, o) : await saveOutfit({ ...o, source: source() })
      toast(`Saved ${done.name}`)
      if (signal.aborted) return
      askBeforeLeaving(null)
      go('/outfits', true)
    } catch (e) {
      page.inert = false
      save.textContent = 'Save'
      save.focus()
      if (!(e instanceof ApiError)) throw e
      if (signal.aborted) toast(`Not saved. ${e.message}`)
      else problem.textContent = e.message
    } finally {
      saving = false
    }
  }

  const page = el(
    'form',
    { class: 'editor', novalidate: true, onsubmit: (e: Event) => { e.preventDefault(); void submit() } },
    el('header', { class: 'row between' }, el('h1', {}, outfit ? outfit.name : 'New outfit'), undo),
    el('div', { class: 'stage' }, board, advice, tools),
    el(
      'section',
      { class: 'pieces', 'aria-label': 'Pieces' },
      el('div', { class: 'pair' },
        el('div', { class: 'text' }, el('label', { for: 'kind' }, 'Kind'), kind),
        el('div', { class: 'text' }, el('label', { for: 'colour' }, 'Colour'), colour)),
      choices,
      none,
    ),
    el('div', { class: 'text named' }, el('label', { for: 'name' }, 'Name'), name),
    el('div', { class: 'save' }, problem, wearing.button, save),
  )
  draw()
  void advise()
  if (dropped.length > 0) {
    const names = dropped.map((i) => i.name).join(' and ')
    problem.textContent = `${names} no longer fits here, because its type changed. It stays in the saved outfit until you save this one.`
  }
  return page
}

export const newCanvas: Screen = async (_params, signal) => {
  const [l, clothes] = await Promise.all([lists(), allItems({}, signal)])
  const q = new URLSearchParams(location.search)
  const wanted = (q.get('items') ?? '').split(',').map(Number)
  const start = fromItems(wanted.flatMap((id) => clothes.find((i) => i.id === id) ?? []))
  return editor(l, clothes, null, start, [], q.get('source') === 'suggested' ? 'suggested' : 'picked', signal)
}

export const oneCanvas: Screen = async ({ id }, signal) => {
  const [l, clothes, outfit] = await Promise.all([lists(), allItems({}, signal), getOutfit(Number(id), signal)])
  const { canvas, dropped } = fit(fromOutfit(outfit))
  return editor(l, clothes, outfit, canvas, dropped, outfit.source, signal)
}
