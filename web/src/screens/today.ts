import { lists, saveOutfit, suggest, wear, type Asked, type Choice, type Lists, type Suggestions } from '../api'
import { fromItems } from '../canvas/model'
import { laidOut } from '../canvas/view'
import { keepMoment, lastMoment } from '../moment'
import type { Screen } from '../router'
import { el } from '../ui/dom'
import { onceButton } from '../ui/once'
import { toast } from '../ui/toast'

const words: Record<string, string> = { bottom: 'bottoms' }

/** "No formal top or shoes yet" */
function lacking(s: Suggestions): string {
  const what = s.missing.map((m) => words[m] ?? m)
  const last = what.pop() ?? ''
  return `No ${s.asked.style} ${what.length > 0 ? `${what.join(', ')} or ${last}` : last} yet`
}

function card(o: Suggestions['outfits'][number], l: Lists) {
  const canvas = fromItems(o.items)
  const pieces = canvas.pieces.map((p) => ({ item_id: p.item.id }))
  const ids = pieces.map((p) => p.item_id)
  const wearing = onceButton('Wear this', 'Worn today', o.worn_today, () => wear({ item_ids: ids, source: 'suggested' }))
  const saving = onceButton('Save', 'Saved', false, async () => toast(`Saved ${(await saveOutfit({ source: 'suggested', pieces })).name}`), 'button plain')
  return el(
    'li',
    { class: 'outfit' },
    laidOut(canvas, l),
    el('ul', { class: 'names', 'aria-label': 'Pieces' }, ...canvas.pieces.map((p) => el('li', {}, el('a', { href: `/items/${p.item.id}` }, p.item.name)))),
    el('ul', { class: 'why quiet', 'aria-label': 'Why' }, ...o.reasons.map((r) => el('li', {}, r))),
    el('div', { class: 'row' }, wearing.button, saving.button, el('a', { class: 'button plain', href: `/canvas?items=${ids.join(',')}&source=suggested` }, 'Open on canvas')),
  )
}

export const today: Screen = async (_params, signal) => {
  const l = await lists()
  const known = (list: Choice[], id: string) => (list.some((c) => c.id === id) ? id : (list[0]?.id ?? ''))
  const last = lastMoment()
  let ask: Partial<Asked> = { occasion: known(l.occasions, last.occasion), style: known(l.styles, last.style) }
  const first = await suggest(ask, signal)

  const say = el('p', { role: 'status' })
  const problem = el('p', { class: 'problem', role: 'alert', hidden: true })
  const results = el('div')

  function draw(s: Suggestions) {
    problem.hidden = true
    if (s.outfits.length === 0) {
      say.textContent = ''
      results.replaceChildren(
        el(
          'section',
          { class: 'notice' },
          el('h2', {}, 'Nothing to suggest yet'),
          el('p', {}, `${lacking(s)}. An outfit needs a top and bottoms, or a dress, and shoes.`),
          el('a', { class: 'button', href: '/items/new' }, 'Add clothes'),
        ),
      )
      return
    }
    say.textContent = s.fallback ? `${lacking(s)}, so these are ${s.style}` : ''
    results.replaceChildren(el('ul', { class: 'outfits', 'aria-label': 'Outfits' }, ...s.outfits.map((o) => card(o, l))))
  }

  let latest = 0
  async function change(part: Partial<Asked>) {
    ask = { ...ask, ...part }
    keepMoment({ occasion: ask.occasion ?? '', style: ask.style ?? '' })
    const mine = ++latest
    try {
      const s = await suggest(ask, signal)
      if (mine === latest) draw(s)
    } catch (e) {
      if (signal.aborted || mine !== latest) return
      problem.textContent = (e as Error).message
      problem.hidden = false
    }
  }

  const chips = (name: 'occasion' | 'style', title: string, list: Choice[]) =>
    el(
      'fieldset',
      { class: 'chips' },
      el('legend', {}, title),
      el('div', {}, ...list.map((c) =>
        el('label', { class: 'chip' }, el('input', { type: 'radio', name, value: c.id, checked: ask[name] === c.id, onchange: () => void change({ [name]: c.id }) }), c.label))),
    )
  const select = (name: 'time' | 'season', title: string, list: Choice[]) => {
    const box = el('select', { id: name, onchange: () => void change({ [name]: box.value }) }, ...list.map((c) => el('option', { value: c.id }, c.label)))
    box.value = first.asked[name]
    return el('div', { class: 'text' }, el('label', { for: name }, title), box)
  }
  draw(first)

  const page = el(
    'div',
    { class: 'today' },
    el('h1', {}, 'What to wear today'),
    el('form', { class: 'moment', 'aria-label': 'What for', onsubmit: (e: Event) => e.preventDefault() },
      chips('occasion', 'Occasion', l.occasions), chips('style', 'Style', l.styles), select('time', 'Time', l.times), select('season', 'Season', l.seasons)),
    problem,
    say,
    results,
  )
  // On a phone the choices run off the side: show the one that is chosen.
  requestAnimationFrame(() => {
    for (const i of page.querySelectorAll<HTMLElement>('.chip:has(input:checked)')) i.scrollIntoView({ block: 'nearest', inline: 'center' })
  })
  return page
}
