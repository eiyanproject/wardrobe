import '@fontsource-variable/instrument-sans/index.css'
import './style.css'
import { watch } from './errors'
import { go, route, start } from './router'
import { newItem, oneItem } from './screens/item'
import { statusPage } from './screens/status'
import { wardrobe } from './screens/wardrobe'
import { el } from './ui/dom'
import { readyToasts } from './ui/toast'

watch()

route('/', 'Wardrobe', async () => {
  go('/wardrobe', true) // until the Today screen exists
  return el('div')
})
route('/wardrobe', 'Wardrobe', wardrobe)
route('/status', 'Status', statusPage)
route('/items/new', 'Add clothes', newItem)
route('/items/:id', 'Item', oneItem)

const main = el('main', { id: 'main', tabindex: '-1' })
const app = document.querySelector('#app')
app?.append(
  el('a', { class: 'skip', href: '#main', target: '_self', onclick: (e: Event) => { e.preventDefault(); main.focus() } }, 'Skip to the page'),
  el(
    'nav',
    { 'aria-label': 'Main' },
    el('a', { class: 'brand', href: '/wardrobe' }, 'Wardrobe'),
    el('a', { href: '/status' }, 'Status'),
    el('a', { class: 'button', href: '/items/new' }, 'Add clothes'),
  ),
  main,
)
readyToasts()
start(main)
