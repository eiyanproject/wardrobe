import { el } from './dom'

/** Asks before something that cannot be undone. The safe answer has the focus. */
export function ask(title: string, text: string, yes: string, no: string): Promise<boolean> {
  return new Promise((done) => {
    // Answered at once: the close event comes later, and something may ask again before it.
    const answer = (say: boolean) => { done(say); box.close() }
    const heading = el('h2', { id: 'ask-title' }, title)
    const box = el(
      'dialog',
      { class: 'ask', 'aria-labelledby': 'ask-title', onclose: () => { done(false); box.remove() } },
      heading,
      el('p', {}, text),
      el(
        'div',
        { class: 'row' },
        el('button', { class: 'button plain', type: 'button', autofocus: true, onclick: () => answer(false) }, no),
        el('button', { class: 'button danger', type: 'button', onclick: () => answer(true) }, yes),
      ),
    )
    document.body.append(box)
    box.showModal()
  })
}

/** Asks for a line of text. null: the person changed their mind. */
export function askText(title: string, label: string, value: string, yes: string): Promise<string | null> {
  return new Promise((done) => {
    const input = el('input', { id: 'ask-text', type: 'text', maxlength: 80, value, autocomplete: 'off', autofocus: true })
    const box = el(
      'dialog',
      { class: 'ask', 'aria-labelledby': 'ask-title', onclose: () => { done(box.returnValue === 'yes' ? input.value : null); box.remove() } },
      el(
        'form',
        { method: 'dialog' },
        el('h2', { id: 'ask-title' }, title),
        el('div', { class: 'text' }, el('label', { for: 'ask-text' }, label), input),
        el(
          'div',
          { class: 'row' },
          el('button', { class: 'button plain', type: 'button', onclick: () => box.close('no') }, 'Cancel'),
          el('button', { class: 'button', type: 'submit', value: 'yes' }, yes),
        ),
      ),
    )
    document.body.append(box)
    box.showModal()
    input.select()
  })
}
