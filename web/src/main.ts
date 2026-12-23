import '@fontsource-variable/instrument-sans/index.css'
import './style.css'
import { watch } from './errors'
import { route, start } from './router'
import { newCanvas, oneCanvas } from './screens/canvas'
import { newItem, oneItem } from './screens/item'
import { outfitsPage } from './screens/outfits'
import { statusPage } from './screens/status'
import { today } from './screens/today'
import { wardrobe } from './screens/wardrobe'
import { el } from './ui/dom'
import { readyToasts } from './ui/toast'

watch()

route('/', 'Today', today)
route('/wardrobe', 'Wardrobe', wardrobe)
route('/canvas', 'Canvas', newCanvas)
route('/canvas/:id', 'Canvas', oneCanvas)
route('/outfits', 'Outfits', outfitsPage)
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
    el('a', { href: '/' }, 'Today'),
    el('a', { href: '/wardrobe' }, 'Wardrobe'),
    el('a', { href: '/outfits' }, 'Outfits'),
    el('a', { class: 'button', href: '/items/new' }, 'Add', el('span', { class: 'rest' }, ' clothes')),
  ),
  main,
  el('footer', {}, el('a', { href: '/status' }, 'Status')),
)
readyToasts()
start(main)
