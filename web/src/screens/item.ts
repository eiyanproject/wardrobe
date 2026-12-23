import { addItem, ApiError, deleteItem, full, getItem, lists, sendPhoto, updateItem, wearsOf, type Choice, type Item, type ItemInput, type Lists } from '../api'
import { back, type Screen } from '../router'
import { shrink } from '../shrink'
import { ask } from '../ui/dialog'
import { el } from '../ui/dom'
import { picture } from '../ui/garment'
import { toast } from '../ui/toast'
import { when } from '../ui/when'

const formalities: Choice[] = [
  { id: '1', label: 'Very casual' },
  { id: '2', label: 'Casual' },
  { id: '3', label: 'Smart' },
  { id: '4', label: 'Smart to formal' },
  { id: '5', label: 'Formal' },
]

/** One field: its choices or box, and the place for its mistake. */
type Field = { node: HTMLElement; inputs: HTMLInputElement[]; problem: HTMLElement }

const values = (f: Field) => f.inputs.filter((i) => i.checked).map((i) => i.value)
const tick = (f: Field, ids: string[]) => { for (const i of f.inputs) i.checked = ids.includes(i.value) }

function choices(name: string, title: string, kind: 'radio' | 'checkbox', list: (Choice & { hex?: string })[], changed: (i: HTMLInputElement) => void, hint?: Node): Field {
  const problem = el('p', { class: 'problem', id: `${name}-problem`, hidden: true })
  const inputs: HTMLInputElement[] = []
  const chip = (c: Choice & { hex?: string }) => {
    const input = el('input', { type: kind, name, value: c.id, onchange: () => changed(input) })
    inputs.push(input)
    return el('label', { class: 'chip' }, input, c.hex ? el('span', { class: 'swatch', '--cloth': c.hex }) : null, c.label)
  }
  const node = el('fieldset', { class: `chips ${name}` }, el('legend', {}, title), hint, problem, el('div', {}, ...list.map(chip)))
  return { node, inputs, problem }
}

function edit(l: Lists, start: Item | null, worn: string, signal: AbortSignal): Node {
  let item = start
  let photo: Promise<Blob> | null = null // chosen but not yet sent
  let saving = false
  const byHand = { seasons: item !== null, formality: item !== null }

  const colours: string[] = [...(item?.colours ?? [])] // in the order they were tapped
  const mainColour = el('p', { class: 'quiet', role: 'status' })

  // --- the picture ---
  const frame = el('div', { class: 'frame' })
  let shown = ''
  const file = el('input', { id: 'photo', type: 'file', accept: 'image/*', class: 'unseen', onchange: choosePhoto })
  const photoLabel = el('label', { class: 'button plain', for: 'photo' })
  const photoProblem = el('p', { class: 'problem', role: 'alert', hidden: true })

  function drawPicture() {
    photoLabel.textContent = shown || item?.photo_id ? 'Change photo' : 'Add a photo'
    if (shown) frame.replaceChildren(el('span', { class: 'picture' }, el('img', { src: shown, alt: 'The photo you chose' })))
    else if (item?.photo_id) frame.replaceChildren(el('span', { class: 'picture' }, el('img', { src: full(item.photo_id), alt: `Photo of ${item.name}` })))
    else frame.replaceChildren(picture({ colours, pattern: values(pattern)[0] ?? 'plain', photo_id: null }, l))
  }

  async function choosePhoto() {
    const f = file.files?.[0]
    if (!f) return
    photoProblem.hidden = true
    const small = shrink(f)
    photo = small
    const blob = await small
    if (photo !== small) return // another one was chosen meanwhile
    if (shown) URL.revokeObjectURL(shown)
    shown = URL.createObjectURL(blob)
    drawPicture()
  }

  // --- the fields ---
  const type = choices('type', 'What is it?', 'radio', l.types, (i) => {
    const t = l.types.find((x) => x.id === i.value)
    if (!t) return
    if (!byHand.seasons) tick(seasons, t.seasons)
    if (!byHand.formality) tick(formality, [String(t.formality)])
    clearProblem(type)
  })
  const colour = choices('colours', 'Colour', 'checkbox', l.colours, (i) => {
    if (i.checked) colours.push(i.value)
    else colours.splice(colours.indexOf(i.value), 1)
    clearProblem(colour)
    drawColours()
    drawPicture()
  }, mainColour)
  const pattern = choices('pattern', 'Pattern', 'radio', l.patterns, () => drawPicture())
  const seasons = choices('seasons', 'Seasons', 'checkbox', l.seasons, () => (byHand.seasons = true), el('p', { class: 'quiet' }, 'None ticked means all year.'))
  const formality = choices('formality', 'How formal', 'radio', formalities, () => (byHand.formality = true))
  const occasions = choices('occasions', 'Only for', 'checkbox', l.occasions, () => undefined, el('p', { class: 'quiet' }, 'None ticked means any occasion.'))

  function drawColours() {
    const first = l.colours.find((c) => c.id === colours[0])
    mainColour.textContent = first ? `Main colour: ${first.label}` : 'The first one you tap is the main colour.'
    for (const i of colour.inputs) i.disabled = !i.checked && colours.length >= 3
  }

  const text = (name: 'name' | 'size' | 'brand' | 'material', label: string, hint = ''): Field => {
    const problem = el('p', { class: 'problem', id: `${name}-problem`, hidden: true })
    const input = el('input', { id: name, name, type: 'text', maxlength: 80, value: item?.[name] ?? '', placeholder: hint, autocomplete: 'off', oninput: () => clearProblem(f) })
    const f = { node: el('div', { class: 'text' }, el('label', { for: name }, label), input, problem), inputs: [input], problem }
    return f
  }
  const name = text('name', 'Name', 'Optional, such as Navy shirt')
  const size = text('size', 'Size')
  const brand = text('brand', 'Brand')
  const material = text('material', 'Material')
  const notes = el('textarea', { id: 'notes', name: 'notes', rows: 3, maxlength: 1000 })
  notes.value = item?.notes ?? ''
  const favourite = el('input', { type: 'checkbox', name: 'favourite', checked: item?.favourite ?? false })
  const fields: Record<string, Field> = { type, colours: colour, name, pattern, seasons, formality, occasions, size, brand, material }

  if (item) {
    tick(type, [item.type])
    tick(colour, item.colours)
    tick(seasons, item.seasons)
    tick(formality, [String(item.formality)])
    tick(occasions, item.occasions)
  }
  tick(pattern, [item?.pattern ?? 'plain'])

  function clearProblem(f: Field) {
    f.problem.hidden = true
    for (const i of f.inputs) { i.removeAttribute('aria-invalid'); i.removeAttribute('aria-describedby') }
  }

  function showProblems(bad: Record<string, string>) {
    let first: HTMLInputElement | undefined
    for (const [k, f] of Object.entries(fields)) {
      clearProblem(f)
      const say = bad[k]
      if (!say) continue
      f.problem.textContent = say
      f.problem.hidden = false
      f.inputs[0]?.setAttribute('aria-describedby', f.problem.id)
      if (f.node instanceof HTMLDivElement) f.inputs[0]?.setAttribute('aria-invalid', 'true')
      if (f.inputs[0]?.closest('details')) more.open = true
      first ??= f.inputs[0]
    }
    first?.focus()
  }

  // --- saving ---
  const problem = el('div', { class: 'problem', role: 'alert' })
  const save = el('button', { class: 'button', type: 'submit' }, 'Save')

  function read(): ItemInput {
    const f = Number(values(formality)[0] ?? 0)
    return {
      type: values(type)[0] ?? '',
      colours,
      name: name.inputs[0]?.value ?? '',
      pattern: values(pattern)[0] ?? 'plain',
      seasons: values(seasons),
      occasions: values(occasions),
      ...(f > 0 ? { formality: f } : {}),
      size: size.inputs[0]?.value ?? '',
      brand: brand.inputs[0]?.value ?? '',
      material: material.inputs[0]?.value ?? '',
      notes: notes.value,
      favourite: favourite.checked,
    }
  }

  /** Says it worked, and goes back unless the person already left. */
  function done(say: string) {
    toast(say)
    if (!signal.aborted) back('/wardrobe')
  }

  /** Runs one change at a time, however often its button is tapped. */
  async function once(work: () => Promise<void>) {
    if (saving) return
    saving = true
    save.disabled = true
    problem.replaceChildren()
    try {
      await work()
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (signal.aborted) toast(`Not saved. ${e.message}`)
      else if (Object.keys(e.fields).length > 0) showProblems(e.fields)
      else problem.replaceChildren(el('p', {}, e.message))
    } finally {
      saving = false
      save.disabled = false
    }
  }

  const submit = () =>
    once(async () => {
      const added = item === null
      item = item ? await updateItem(item.id, read()) : await addItem(read())
      while (photo) {
        const sending = photo
        try {
          await sendPhoto(item.id, await sending)
          if (photo === sending) photo = null // else another was chosen meanwhile
        } catch (e) {
          if (!(e instanceof ApiError)) throw e
          if (signal.aborted) {
            toast(`Saved ${item.name}, but its photo did not upload`)
            return
          }
          // The item exists now: from here on this page edits it.
          history.replaceState(history.state, '', `/items/${item.id}`)
          heading.textContent = item.name
          problem.replaceChildren(
            el('p', {}, `Saved, but the photo did not upload. ${e.message}`),
            el('button', { class: 'button plain', type: 'button', onclick: () => void submit() }, 'Try again'),
          )
          return
        }
      }
      done(added ? `Added ${item.name}` : `Saved ${item.name}`)
    })

  const change = (input: ItemInput, say: string) =>
    once(async () => {
      if (!item) return
      await updateItem(item.id, input)
      done(`${say} ${item.name}`)
    })

  const remove = async () => {
    if (!item || !(await ask(`Delete ${item.name}?`, 'Its photo and details are removed for good. Retire it instead to keep them.', 'Delete', 'Keep it'))) return
    await once(async () => {
      if (!item) return
      await deleteItem(item.id)
      done(`Deleted ${item.name}`)
    })
  }

  const more = el(
    'details',
    { open: item !== null },
    el('summary', {}, 'More details'),
    el('div', { class: 'stack' }, pattern.node, seasons.node, formality.node, occasions.node,
      el('div', { class: 'pair' }, size.node, brand.node, material.node),
      el('div', { class: 'text' }, el('label', { for: 'notes' }, 'Notes'), notes)),
  )
  const heading = el('h1', {}, item ? item.name : 'Add clothes')
  drawColours()
  drawPicture()

  return el(
    'form',
    { class: 'item', novalidate: true, onsubmit: (e: Event) => { e.preventDefault(); void submit() } },
    heading,
    el('div', { class: 'side' }, frame, file, photoLabel, photoProblem, worn && el('p', { class: 'quiet' }, worn)),
    el(
      'div',
      { class: 'stack' },
      type.node,
      colour.node,
      name.node,
      el('label', { class: 'chip wide' }, favourite, 'Favourite'),
      more,
      item &&
        el(
          'div',
          { class: 'row' },
          item.retired_at
            ? el('button', { class: 'button plain', type: 'button', onclick: () => void change({ retired: false }, 'Brought back') }, 'Bring back')
            : el('button', { class: 'button plain', type: 'button', onclick: () => void change({ retired: true }, 'Retired') }, 'Retire'),
          el('button', { class: 'button plain danger-text', type: 'button', onclick: () => void remove() }, 'Delete'),
        ),
    ),
    el('div', { class: 'save' }, problem, save),
  )
}

export const newItem: Screen = async (_params, signal) => edit(await lists(), null, '', signal)

export const oneItem: Screen = async ({ id }, signal) => {
  const [l, item, { wears, today }] = await Promise.all([lists(), getItem(Number(id), signal), wearsOf(Number(id), signal)])
  const last = wears[0] ? when(wears[0].date, today) : ''
  const worn = wears.length === 0 ? 'Not worn yet' : wears.length === 1 ? `Worn once, ${last}` : `Worn ${wears.length} times, last ${last}`
  return edit(l, item, worn, signal)
}
