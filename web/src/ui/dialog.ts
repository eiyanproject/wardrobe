import { el } from './dom'

/** Asks before something that cannot be undone. The safe answer has the focus. */
export function ask(title: string, text: string, yes: string, no: string): Promise<boolean> {
  return new Promise((done) => {
    const heading = el('h2', { id: 'ask-title' }, title)
    const box = el(
      'dialog',
      { class: 'ask', 'aria-labelledby': 'ask-title', onclose: () => { done(box.returnValue === 'yes'); box.remove() } },
      heading,
      el('p', {}, text),
      el(
        'div',
        { class: 'row' },
        el('button', { class: 'button plain', type: 'button', autofocus: true, onclick: () => box.close('no') }, no),
        el('button', { class: 'button danger', type: 'button', onclick: () => box.close('yes') }, yes),
      ),
    )
    document.body.append(box)
    box.showModal()
  })
}
