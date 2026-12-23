import { itemQuery, items, lists, type Choice, type Filter, type Item, type Lists } from '../api'
import { add, empty, remove, type Canvas } from '../canvas/model'
import type { Screen } from '../router'
import { el, plural } from '../ui/dom'
import { picture, seasonNames, styleName } from '../ui/garment'

type Group = 'colour' | 'season' | 'style' | 'type'

function readFilter(): Filter {
  const q = new URLSearchParams(location.search)
  const many = (k: string) => (q.get(k) ?? '').split(',').filter(Boolean)
  return { type: many('type'), colour: many('colour'), season: many('season'), style: many('style'), slot: many('slot'), retired: q.get('retired') === '1' }
}

const count = (f: Filter) =>
  (f.type?.length ?? 0) + (f.colour?.length ?? 0) + (f.season?.length ?? 0) + (f.style?.length ?? 0) + (f.slot?.length ?? 0) + (f.retired ? 1 : 0)

function card(i: Item, l: Lists, pick: HTMLInputElement | null) {
  return el(
    'li',
    { class: 'tile' },
    el(
      'a',
      { class: 'card', href: `/items/${i.id}` },
      picture(i, l),
      el('span', { class: 'name' }, i.name, i.favourite && el('span', { class: 'favourite' }, el('span', { class: 'unseen' }, ' (favourite)'))),
      el('span', { class: 'quiet' }, `${styleName(i.formality)}, ${seasonNames(i, l)}`),
    ),
    pick && el('label', { class: 'pick' }, pick, el('span', { class: 'unseen' }, `Pick ${i.name}`)),
  )
}

export const wardrobe: Screen = async (_params, signal) => {
  let filter = readFilter()
  const [l, first] = await Promise.all([lists(), items(filter, signal)])

  const found = el('p', { class: 'quiet', role: 'status' })
  const results = el('div', { class: 'results' })
  const open = el('button', { class: 'button plain narrow', type: 'button', onclick: () => showSheet() })
  const done = el('button', { class: 'button', type: 'button', onclick: () => sheet.close() })
  const problem = el('p', { class: 'problem', role: 'alert', hidden: true })
  const panel = el('form', { class: 'filters', 'aria-label': 'Filters', onsubmit: (e: Event) => e.preventDefault() })
  const aside = el('div', { class: 'aside' }, panel)
  const sheet = el('dialog', { class: 'sheet', 'aria-label': 'Filters', onclose: () => aside.append(panel) }, el('div', { class: 'sheet-end' }, done))

  // Turning the phone can make room for the side panel; put it back there.
  matchMedia('(width >= 700px)').addEventListener('change', () => sheet.close(), { signal })

  function showSheet() {
    sheet.prepend(panel)
    sheet.showModal()
  }

  // --- clothes picked for an outfit; they stay picked while the filters change ---
  let picked: Canvas = empty
  const boxes = new Map<number, HTMLInputElement>()
  const pickedCount = el('p', { role: 'status' })
  const pickedNow = el('div', { class: 'picked' })
  const openCanvas = el('a', { class: 'button' }, 'Open on canvas')
  const bar = el('div', { class: 'save', hidden: true }, pickedCount, pickedNow, el('button', { class: 'button plain', type: 'button', onclick: () => pickTo(empty) }, 'Clear'), openCanvas)

  function pickTo(next: Canvas) {
    picked = next
    const on = picked.pieces.map((p) => p.item.id)
    for (const [id, box] of boxes) box.checked = on.includes(id)
    bar.hidden = on.length === 0
    pickedCount.textContent = on.length > 0 ? `${on.length} picked` : ''
    pickedNow.replaceChildren(...picked.pieces.map((p) => picture(p.item, l)))
    openCanvas.setAttribute('href', `/canvas?items=${on.join(',')}`)
  }

  function pickBox(i: Item) {
    if (i.retired_at) return null
    // One of each kind, as on the canvas: another shirt takes the place of the first.
    const box = el('input', { type: 'checkbox', checked: picked.pieces.some((p) => p.item.id === i.id), onchange: () => pickTo(box.checked ? add(picked, i) : remove(picked, i.slot)) })
    boxes.set(i.id, box)
    return box
  }

  function draw(list: Item[]) {
    const n = count(filter)
    open.textContent = n > 0 ? `Filters (${n})` : 'Filters'
    done.textContent = `Show ${plural(list.length, 'item')}`
    found.textContent = list.length > 0 ? plural(list.length, filter.retired ? 'retired item' : 'item') : ''
    problem.hidden = true
    boxes.clear()
    if (list.length > 0) {
      results.replaceChildren(el('ul', { class: 'grid', 'aria-label': 'Clothes' }, ...list.map((i) => card(i, l, pickBox(i)))))
    } else if (n > 0) {
      results.replaceChildren(
        el('section', { class: 'notice' }, el('h2', {}, 'Nothing matches these filters'), el('button', { class: 'button', type: 'button', onclick: clear }, 'Clear filters')),
      )
    } else {
      results.replaceChildren(
        el(
          'section',
          { class: 'notice' },
          el('h2', {}, 'Nothing here yet'),
          el('p', {}, 'Add a few things you wear often. A photo helps, but the type and colour are enough.'),
          el('a', { class: 'button', href: '/items/new' }, 'Add clothes'),
        ),
      )
    }
  }

  let latest = 0
  async function change(next: Filter) {
    filter = next
    history.replaceState(history.state, '', location.pathname + itemQuery(filter))
    const mine = ++latest
    try {
      const list = await items(filter, signal)
      if (mine === latest) draw(list)
    } catch (e) {
      if (signal.aborted || mine !== latest) return
      problem.textContent = (e as Error).message
      problem.hidden = false
    }
  }

  function clear() {
    for (const box of panel.querySelectorAll<HTMLInputElement>('input')) box.checked = false
    void change({})
  }

  const toggle = (g: Group, id: string, on: boolean) => {
    const rest = (filter[g] ?? []).filter((x) => x !== id)
    void change({ ...filter, [g]: on ? [...rest, id] : rest })
  }

  const group = (g: Group, title: string, choices: (Choice & { hex?: string })[]) =>
    el(
      'fieldset',
      { class: `choices ${g}` },
      el('legend', {}, title),
      ...choices.map((c) =>
        el(
          'label',
          {},
          el('input', {
            type: 'checkbox',
            checked: filter[g]?.includes(c.id) ?? false,
            onchange: (e: Event) => toggle(g, c.id, (e.target as HTMLInputElement).checked),
          }),
          c.hex ? el('span', { class: 'swatch', '--cloth': c.hex }) : null,
          c.label,
        ),
      ),
    )

  panel.append(
    group('colour', 'Colour', l.colours),
    group('season', 'Season', l.seasons),
    group('style', 'Style', l.styles),
    group('type', 'Type', l.types),
    el(
      'fieldset',
      { class: 'choices' },
      el('legend', {}, 'Put away'),
      el('label', {}, el('input', { type: 'checkbox', checked: filter.retired ?? false, onchange: (e: Event) => void change({ ...filter, retired: (e.target as HTMLInputElement).checked }) }), 'Show retired clothes'),
    ),
    el('button', { class: 'button plain', type: 'button', onclick: clear }, 'Clear filters'),
  )
  draw(first)

  return el(
    'div',
    { class: 'wardrobe' },
    el('header', { class: 'head' }, el('h1', {}, 'Wardrobe'), found, open),
    aside,
    el('div', {}, problem, results, bar),
    sheet,
  )
}
