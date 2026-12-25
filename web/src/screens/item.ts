import { addItem, ApiError, deleteItem, dropPhoto, full, getItem, lists, sendPhoto, sendWaiting, updateItem, waitingPhotos, wearsOf, type Choice, type Item, type ItemInput, type Lists, type Photo, type Tagged } from '../api'
import { back, type Screen } from '../router'
import { shrink } from '../shrink'
import { follow, type Progress } from '../tagging'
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
type Field = { node: HTMLElement; inputs: HTMLInputElement[]; problem: HTMLElement; guesses: HTMLElement; mark: HTMLElement }

/** A photo that is not in the item yet. id 0: not on the server either. */
type Shot = { id: number; blob: Blob | null; ready: Promise<void>; bad: ApiError | null; over: AbortController }

const values = (f: Field) => f.inputs.filter((i) => i.checked).map((i) => i.value)
const tick = (f: Field, ids: string[]) => { for (const i of f.inputs) i.checked = ids.includes(i.value) }

/** What a photo adds to a field: its guesses as buttons, and a mark on what it filled in. */
const fromPhoto = () => ({
  guesses: el('div', { class: 'guesses', hidden: true }),
  mark: el('span', { class: 'suggested', hidden: true }, ' Suggested'),
})

function choices(name: string, title: string, kind: 'radio' | 'checkbox', list: (Choice & { hex?: string })[], changed: (i: HTMLInputElement) => void, hint?: Node): Field {
  const problem = el('p', { class: 'problem', id: `${name}-problem`, hidden: true })
  const inputs: HTMLInputElement[] = []
  const chip = (c: Choice & { hex?: string }) => {
    const input = el('input', { type: kind, name, value: c.id, onchange: () => changed(input), onclick: () => kind === 'radio' && changed(input) }) // tapping what is ticked already is a choice too
    inputs.push(input)
    return el('label', { class: 'chip' }, input, c.hex ? el('span', { class: 'swatch', '--cloth': c.hex }) : null, c.label)
  }
  const { guesses, mark } = fromPhoto()
  const node = el('fieldset', { class: `chips ${name}` }, el('legend', {}, title, mark), hint, problem, guesses, el('div', {}, ...list.map(chip)))
  return { node, inputs, problem, guesses, mark }
}

function edit(l: Lists, start: Item | null, worn: string, waiting: Photo[], signal: AbortSignal): Node {
  let item = start
  let shot: Shot | null = null
  let label: Shot | null = null
  let saving = false
  const byHand = { seasons: item !== null, formality: item !== null, pattern: item !== null }
  const key = Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, '0')).join('')
  let shoes = false // the photo shows shoes, whose kind must be chosen

  const colours: string[] = [...(item?.colours ?? [])] // in the order they were tapped
  const mainColour = el('p', { class: 'quiet', role: 'status' })

  // --- the picture ---
  const frame = el('div', { class: 'frame' })
  let shown = ''
  const file = el('input', { id: 'photo', type: 'file', accept: 'image/*', class: 'unseen', onchange: choosePhoto })
  const photoLabel = el('label', { class: 'button plain', for: 'photo' })
  const removePhoto = el('button', { class: 'button plain', type: 'button', onclick: () => { forget(shot); shot = null; clearPhoto(); unsuggest() } }, 'Remove photo')
  const photoProblem = el('p', { class: 'problem', role: 'alert', hidden: true })
  const oldPhoto = el('p', { class: 'quiet', hidden: true }, 'This photo is from an earlier visit.')

  const plain = el('input', { type: 'checkbox', name: 'plain_photo', checked: item?.plain_photo ?? false, onchange: () => drawPicture() })
  const plainChip = el('label', { class: 'chip wide' }, plain, 'Use plain photo on the canvas')

  function drawPicture() {
    photoLabel.textContent = shown || item?.photo_id ? 'Change photo' : 'Add a photo'
    removePhoto.hidden = !shown
    plainChip.hidden = !item?.cutout_id || shown !== '' // a new photo gets a new cut-out
    if (shown) frame.replaceChildren(el('span', { class: 'picture' }, el('img', { src: shown, alt: 'The photo you chose' })))
    else if (item?.photo_id) frame.replaceChildren(el('span', { class: 'picture' }, el('img', { src: full((!plain.checked && item.cutout_id) || item.photo_id), alt: `Photo of ${item.name}` })))
    else frame.replaceChildren(picture({ colours, pattern: values(pattern)[0] ?? 'plain', photo_id: null }, l))
  }

  /** Takes the chosen photo off the form, with what came from it. */
  function clearPhoto() {
    if (shown.startsWith('blob:')) URL.revokeObjectURL(shown)
    shown = ''
    shoes = false
    oldPhoto.hidden = true
    garmentSays.say('')
    garmentSays.retry(null)
    for (const f of [type, colour]) f.guesses.hidden = true
    drawPicture()
  }

  /** Takes back what a photo filled in and the person has not confirmed. */
  function unsuggest() {
    if (!type.mark.hidden) {
      type.mark.hidden = true
      tick(type, [])
      if (!byHand.seasons) tick(seasons, [])
      if (!byHand.formality) tick(formality, [])
    }
    if (!pattern.mark.hidden) {
      pattern.mark.hidden = true
      tick(pattern, ['plain'])
    }
    drawPicture()
  }

  function show(src: string) {
    if (shown.startsWith('blob:')) URL.revokeObjectURL(shown)
    shown = src
    drawPicture()
  }

  /** Stops following a photo, and removes it from the server if it waits there. */
  function forget(s: Shot | null) {
    if (!s) return
    s.over.abort()
    void s.ready.then(() => (s.id > 0 ? dropPhoto(s.id) : undefined)).catch(() => undefined) // if this fails, the clean-up finds it
  }

  /** A shot's own signal, which also ends with the page. */
  const until = (over: AbortController) => AbortSignal.any([signal, over.signal])
  const fresh = (id = 0): Shot => ({ id, blob: null, ready: Promise.resolve(), bad: null, over: new AbortController() })

  function choosePhoto() {
    const f = file.files?.[0]
    if (!f) return
    file.value = '' // so that the same file can be chosen again
    photoProblem.hidden = true
    forget(shot)
    const s = fresh()
    shot = s
    s.ready = (async () => {
      const blob = await shrink(f)
      s.blob = blob
      if (s.over.signal.aborted) return
      clearPhoto()
      unsuggest()
      show(URL.createObjectURL(blob))
      if (item) return // a saved item gets it on Save, and has its tags already
      try {
        const p = await sendWaiting(blob, 'garment')
        s.id = p.id
        void follow(p.job, garmentSays, useGarment, until(s.over))
      } catch (e) {
        if (!(e instanceof ApiError)) throw e
        if (e.code !== 'unsupported_photo' && e.code !== 'too_large') return // Save tries again
        s.bad = e
        if (shot !== s) return
        shot = null
        clearPhoto()
        photoProblem.textContent = e.message
        photoProblem.hidden = false
      }
    })()
  }

  function chooseLabel() {
    const f = labelFile.files?.[0]
    if (!f) return
    labelFile.value = ''
    dropLabel()
    const s = fresh()
    setLabel(s)
    labelSays.say('Reading the label\u2026')
    const owner = item // Save may make one while this is on its way
    s.ready = (async () => {
      try {
        const blob = await shrink(f)
        s.blob = blob
        if (s.over.signal.aborted) return
        const p = await (owner ? sendPhoto(owner.id, blob, 'label') : sendWaiting(blob, 'label'))
        if (!owner) s.id = p.id
        else if (label === s) setLabel(null) // it is the item's already
        void follow(p.job, labelSays, useLabel, until(s.over))
      } catch (e) {
        if (!(e instanceof ApiError)) throw e
        if (label !== s) return
        if (e.code !== 'unsupported_photo' && e.code !== 'too_large') {
          labelSays.say(`${e.message} Save tries again.`)
          return
        }
        s.bad = e
        setLabel(null)
        labelSays.say(e.message)
      }
    })()
  }

  function setLabel(s: Shot | null) {
    label = s
    removeLabel.hidden = !s
    if (!s) oldLabel.hidden = true
  }

  /** Takes the label off the form, with what it filled in. */
  function dropLabel() {
    forget(label)
    setLabel(null)
    oldLabel.hidden = true
    for (const f of [size, material]) {
      if (!f.mark.hidden && f.inputs[0]) f.inputs[0].value = ''
      f.mark.hidden = true
    }
    labelSays.say('')
    labelSays.retry(null)
  }

  // --- what the photo says ---
  function progress(): Progress & { node: HTMLElement } {
    const text = el('p', { class: 'quiet', role: 'status' })
    const button = el('button', { class: 'button plain', type: 'button', hidden: true, onclick: () => retry?.() }, 'Try again')
    let retry: (() => void) | null = null
    return {
      node: el('div', { class: 'says' }, text, button),
      say: (t) => { if (text.textContent !== t) text.textContent = t },
      retry: (again) => { retry = again; button.hidden = !again },
    }
  }
  const garmentSays = progress()
  const labelSays = progress()

  /** Offers ids as buttons that do what tapping the choice itself does. */
  function offer(f: Field, title: string, ids: string[], from: Choice[]) {
    const tap = (id: string) => f.inputs.find((i) => i.value === id)
    f.guesses.replaceChildren(
      el('span', {}, title),
      ...ids.map((id) => {
        const b = el('button', { class: 'chip', type: 'button', value: id, onclick: () => { b.remove(); f.guesses.hidden = !f.guesses.querySelector('button'); tap(id)?.click(); tap(id)?.focus() } }, `${from.find((c) => c.id === id)?.label ?? id}?`)
        return b
      }),
    )
    f.guesses.hidden = ids.length === 0
  }

  /** Nothing the person has filled in changes, and Save is what makes it count. */
  function useGarment(t: Tagged): string {
    let some = false
    if (values(type).length === 0 && t.types.length > 0) {
      const sure = t.type !== '' && !t.confirm_type
      shoes = t.confirm_type
      if (sure) {
        tick(type, [t.type])
        type.mark.hidden = false
        followType(t.type)
      }
      offer(type, shoes ? 'Which shoes are these?' : sure ? 'Or is it' : 'Looks like', t.types.map((g) => g.id).filter((id) => !sure || id !== t.type), l.types)
      some = true
    }
    if (colours.length === 0 && t.colours.length > 0) {
      offer(colour, 'Looks like', t.colours.map((c) => c.id), l.colours)
      some = true
    }
    if (!byHand.pattern && t.pattern !== '') {
      tick(pattern, [t.pattern])
      pattern.mark.hidden = false
      some = true
    }
    drawPicture()
    return some ? 'These tags come from your photo. Check them before you save.' : 'Nothing to add from your photo. You can fill this in by hand.'
  }

  function useLabel(t: Tagged): string {
    for (const [f, v] of [[size, t.size], [material, t.material]] as const) {
      const box = f.inputs[0]
      if (!box || box.value !== '' || v === '') continue
      box.value = v
      f.mark.hidden = false
    }
    return t.text === '' ? 'No words found on the label.' : `The label says: ${t.text.replace(/\s+/g, ' ').slice(0, 200)}`
  }

  // --- the fields ---
  /** Season and formality follow the type until they are set by hand. */
  function followType(id: string) {
    const t = l.types.find((x) => x.id === id)
    if (!t) return
    if (!byHand.seasons) tick(seasons, t.seasons)
    if (!byHand.formality) tick(formality, [String(t.formality)])
  }

  const type = choices('type', 'What is it?', 'radio', l.types, (i) => {
    followType(i.value)
    type.mark.hidden = true
    if (shoes) type.guesses.hidden = true
    clearProblem(type)
  })
  const colour = choices('colours', 'Colour', 'checkbox', l.colours, (i) => {
    colour.guesses.querySelector(`button[value="${i.value}"]`)?.remove() // answered
    colour.guesses.hidden ||= !colour.guesses.querySelector('button')
    if (i.checked) colours.push(i.value)
    else colours.splice(colours.indexOf(i.value), 1)
    clearProblem(colour)
    drawColours()
    drawPicture()
  }, mainColour)
  const pattern = choices('pattern', 'Pattern', 'radio', l.patterns, () => {
    byHand.pattern = true
    pattern.mark.hidden = true
    drawPicture()
  })
  const seasons = choices('seasons', 'Seasons', 'checkbox', l.seasons, () => (byHand.seasons = true), el('p', { class: 'quiet' }, 'None ticked means all year.'))
  const formality = choices('formality', 'How formal', 'radio', formalities, () => (byHand.formality = true))
  const occasions = choices('occasions', 'Only for', 'checkbox', l.occasions, () => undefined, el('p', { class: 'quiet' }, 'None ticked means any occasion.'))

  function drawColours() {
    const first = l.colours.find((c) => c.id === colours[0])
    mainColour.textContent = first ? `Main colour: ${first.label}` : 'The first one you tap is the main colour.'
    for (const i of colour.inputs) i.disabled = !i.checked && colours.length >= 3
  }

  const labelFile = el('input', { id: 'label', type: 'file', accept: 'image/*', class: 'unseen', onchange: chooseLabel })
  const removeLabel = el('button', { class: 'button plain', type: 'button', hidden: true, onclick: dropLabel }, 'Remove label')
  const oldLabel = el('p', { class: 'quiet', hidden: true }, 'This label is from an earlier visit.')
  const text = (name: 'name' | 'size' | 'brand' | 'material', label: string, hint = ''): Field => {
    const problem = el('p', { class: 'problem', id: `${name}-problem`, hidden: true })
    const input = el('input', { id: name, name, type: 'text', maxlength: 80, value: item?.[name] ?? '', placeholder: hint, autocomplete: 'off', oninput: () => { clearProblem(f); f.mark.hidden = true } })
    const { guesses, mark } = fromPhoto()
    const f = { node: el('div', { class: 'text' }, el('label', { for: name }, label, mark), input, problem), inputs: [input], problem, guesses, mark }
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
    if (shoes && bad['type']) bad['type'] = 'Which shoes are these?'
    if (bad['photos']) { // removed from the server since
      shot = null
      setLabel(null)
      clearPhoto()
      photoProblem.textContent = bad['photos']
      photoProblem.hidden = false
    }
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
      ...(plainChip.hidden ? {} : { plain_photo: plain.checked }),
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
      const sent = [shot, label].filter((s) => s !== null && s.id > 0)
      const input = { ...read(), photos: sent.map((s) => s?.id ?? 0) }
      item = item ? await updateItem(item.id, input) : await addItem(input, key)
      if (shot && sent.includes(shot)) shot = null
      if (label && sent.includes(label)) setLabel(null)
      // Not on the server yet: the item is safe, now the rest.
      while (shot ?? label) {
        const s: Shot = (shot ?? label) as Shot
        const kind = s === shot ? 'garment' : 'label'
        try {
          await s.ready
          if (s.bad) throw s.bad
          if (s !== shot && s !== label) continue // sent already, or another was chosen meanwhile
          if (s.id > 0) await updateItem(item.id, { photos: [s.id] })
          else if (s.blob) await sendPhoto(item.id, s.blob, kind)
          if (shot === s) shot = null
          if (label === s) setLabel(null)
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
      el('div', { class: 'label' }, labelFile, el('div', { class: 'row' }, el('label', { class: 'button plain', for: 'label' }, 'Read the care label'), removeLabel), oldLabel, labelSays.node),
      el('div', { class: 'pair' }, size.node, brand.node, material.node),
      el('div', { class: 'text' }, el('label', { for: 'notes' }, 'Notes'), notes)),
  )
  const heading = el('h1', {}, item ? item.name : 'Add clothes')
  drawColours()
  drawPicture()

  // Photos from a visit that ended before Save.
  const [kept, keptLabel] = (['garment', 'label'] as const).map((k) => waiting.find((p) => p.kind === k))
  if (kept) {
    shot = fresh(kept.id)
    show(full(kept.id))
    oldPhoto.hidden = false
    void follow(kept.job, garmentSays, useGarment, until(shot.over))
  }
  if (keptLabel) {
    const s = fresh(keptLabel.id)
    setLabel(s)
    oldLabel.hidden = false
    more.open = true
    void follow(keptLabel.job, labelSays, useLabel, until(s.over))
  }

  return el
(
    'form',
    { class: 'item', novalidate: true, onsubmit: (e: Event) => { e.preventDefault(); void submit() } },
    heading,
    el('div', { class: 'side' }, frame, el('div', { class: 'stack' }, file, el('div', { class: 'row' }, photoLabel, removePhoto), item?.cutout_id ? plainChip : null, photoProblem, oldPhoto, garmentSays.node), worn && el('p', { class: 'quiet' }, worn)),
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

export const newItem: Screen = async (_params, signal) => {
  // Without the waiting photos the form still works.
  const [l, waiting] = await Promise.all([lists(), waitingPhotos(signal).catch(() => [])])
  return edit(l, null, '', waiting, signal)
}

export const oneItem: Screen = async ({ id }, signal) => {
  const [l, item, { wears, today }] = await Promise.all([lists(), getItem(Number(id), signal), wearsOf(Number(id), signal)])
  const last = wears[0] ? when(wears[0].date, today) : ''
  const worn = wears.length === 0 ? 'Not worn yet' : wears.length === 1 ? `Worn once, ${last}` : `Worn ${wears.length} times, last ${last}`
  return edit(l, item, worn, [], signal)
}
