// Every call to the server. Failures are always an ApiError with words that
// can be shown, except leaving a page, which stays an AbortError.

export type Item = {
  id: number
  name: string
  type: string
  slot: string
  formality: number
  pattern: string
  favourite: boolean
  notes: string
  size: string
  brand: string
  material: string
  colours: string[]
  seasons: string[]
  occasions: string[]
  retired_at: string | null
  photo_id: number | null
  cutout_id: number | null
  plain_photo: boolean
}

export type Choice = { id: string; label: string }
export type ItemType = Choice & { slot: string; formality: number; seasons: string[] }
export type Colour = Choice & { hex: string; neutral: boolean; dark: boolean }
export type Style = Choice & { min: number; max: number }
export type Lists = {
  types: ItemType[]
  colours: Colour[]
  styles: Style[]
  slots: Choice[]
  seasons: Choice[]
  occasions: Choice[]
  times: Choice[]
  patterns: Choice[]
}

export type Filter = {
  type?: string[]
  colour?: string[]
  season?: string[]
  style?: string[]
  slot?: string[]
  retired?: boolean
}

export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly fields: Record<string, string> = {},
    readonly requestId = '',
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

async function call<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const init: RequestInit = { method }
  if (signal) init.signal = signal
  if (body instanceof FormData) init.body = body
  else if (body !== undefined) {
    init.body = JSON.stringify(body)
    init.headers = { 'Content-Type': 'application/json' }
  }
  let res: Response
  let text: string
  try {
    res = await fetch(`/api/v1${path}`, init)
    text = await res.text()
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') throw e
    throw new ApiError('offline', 'The wardrobe cannot be reached. Check your connection and try again.')
  }
  let data: unknown
  try {
    data = text === '' ? undefined : JSON.parse(text)
  } catch {
    data = null
  }
  if (res.ok && data !== null) return data as T
  const e = (data as { error?: { code: string; message: string; request_id: string; fields?: Record<string, string> } } | null | undefined)?.error
  if (!e) throw new ApiError('bad_answer', 'The server did not answer properly. Try again.')
  throw new ApiError(e.code, e.message, e.fields, e.request_id)
}

export function itemQuery(f: Filter): string {
  const q = new URLSearchParams()
  for (const k of ['type', 'colour', 'season', 'style', 'slot'] as const) {
    const v = f[k]
    if (v && v.length > 0) q.set(k, v.join(','))
  }
  if (f.retired) q.set('retired', '1')
  const s = q.toString()
  return s ? `?${s}` : ''
}

export const items = async (f: Filter, signal?: AbortSignal) =>
  (await call<{ items: Item[] }>('GET', `/items${itemQuery(f)}`, undefined, signal)).items

export type ItemInput = Partial<Omit<Item, 'id' | 'slot' | 'retired_at' | 'photo_id' | 'cutout_id'>> & { retired?: boolean; photos?: number[] }

export const getItem = (id: number, signal?: AbortSignal) => call<Item>('GET', `/items/${id}`, undefined, signal)
/** key stays the same when a form is sent again, so that makes no second item. */
export const addItem = (i: ItemInput, key: string) => call<Item>('POST', '/items', { ...i, key })
export const updateItem = (id: number, i: ItemInput) => call<Item>('PATCH', `/items/${id}`, i)
export const deleteItem = (id: number) => call<void>('DELETE', `/items/${id}`)

export type Guess = { id: string; confidence: number }
/** What a photo seems to show. Empty: not clear enough to suggest. */
export type Tagged = {
  type: string
  types: Guess[]
  confirm_type: boolean
  pattern: string
  colours: { id: string; share: number }[]
  text: string
  size: string
  material: string
}
export type TagJob = { id: number; photo_id: number; state: 'queued' | 'running' | 'done' | 'failed'; tagger: string; result?: Tagged }
export type PhotoKind = 'garment' | 'label'
export type Photo = { id: number; kind: PhotoKind; job: TagJob | null }

const form = (photo: Blob) => {
  const f = new FormData()
  f.append('photo', photo, 'photo')
  return f
}
export const sendPhoto = (item: number, photo: Blob, kind: PhotoKind = 'garment') => call<Photo>('POST', `/items/${item}/photos?kind=${kind}`, form(photo))

/** A photo whose item is not saved yet. It waits on the server for a week. */
export const sendWaiting = (photo: Blob, kind: PhotoKind) => call<Photo>('POST', `/photos?kind=${kind}`, form(photo))
export const waitingPhotos = async (signal?: AbortSignal) => (await call<{ photos: Photo[] }>('GET', '/photos', undefined, signal)).photos
export const dropPhoto = (id: number) => call<void>('DELETE', `/photos/${id}`)

export const tagJob = (id: number, signal?: AbortSignal) => call<TagJob>('GET', `/tag-jobs/${id}`, undefined, signal)
export const tagAgain = (photo: number) => call<TagJob>('POST', `/photos/${photo}/tag`)

export type Summary = { version: string; uptime_s: number; items: number; photo_bytes: number; tagger: string; queue: Record<TagJob['state'], number>; errors_24h: number }
export type ErrorRow = { id: number; at: string; kind: string; message: string; route: string; request_id: string }

export async function status(signal?: AbortSignal) {
  const [summary, { errors }] = await Promise.all([
    call<Summary>('GET', '/debug/summary', undefined, signal),
    call<{ errors: ErrorRow[] }>('GET', '/debug/errors?limit=20', undefined, signal),
  ])
  return { summary, errors }
}

let known: Promise<Lists> | undefined
/** The fixed lists; asked for once, and again only after a failure. */
export function lists(): Promise<Lists> {
  known ??= call<Lists>('GET', '/lists').catch((e: unknown) => {
    known = undefined
    throw e
  })
  return known
}

export const thumb = (photo: number) => `/api/v1/photos/${photo}/thumb`
export const full = (photo: number) => `/api/v1/photos/${photo}`

export type Source = 'suggested' | 'picked'
export type PieceInput = { item_id: number; x?: number; y?: number; scale?: number; layer?: number }
export type Outfit = {
  id: number
  name: string
  source: Source
  last_worn: string
  pieces: { item_id: number; slot: string; x: number | null; y: number | null; scale: number | null; layer: number | null; item: Item }[]
}
export type Asked = { occasion: string; style: string; time: string; season: string }
export type Suggestions = {
  asked: Asked
  outfits: { items: Item[]; reasons: string[]; worn_today: boolean; saved: boolean }[]
  missing: string[]
  why: Record<string, 'season' | 'occasion'>
  style: string
  fallback: boolean
}

export const suggest = (q: Partial<Asked>, signal?: AbortSignal) =>
  call<Suggestions>('GET', `/suggestions?${new URLSearchParams(Object.entries(q).filter(([, v]) => v))}`, undefined, signal)
export const check = (item_ids: number[], q: Partial<Asked>, signal?: AbortSignal) =>
  call<{ reasons: string[] }>('POST', '/outfits/check', { item_ids, ...q }, signal)

export const outfits = (signal?: AbortSignal) => call<{ outfits: Outfit[]; today: string }>('GET', '/outfits', undefined, signal)
export const getOutfit = (id: number, signal?: AbortSignal) => call<Outfit>('GET', `/outfits/${id}`, undefined, signal)
export const saveOutfit = (o: { name?: string; source: Source; pieces: PieceInput[] }) => call<Outfit>('POST', '/outfits', o)
export const updateOutfit = (id: number, o: { name?: string; pieces?: PieceInput[] }) => call<Outfit>('PATCH', `/outfits/${id}`, o)
export const deleteOutfit = (id: number) => call<void>('DELETE', `/outfits/${id}`)

export const wear = (w: { outfit_id: number } | { item_ids: number[]; source: Source }) => call<{ id: number }>('POST', '/wears', w)
export const wearsOf = (item: number, signal?: AbortSignal) => call<{ wears: { date: string }[]; today: string }>('GET', `/wears?item=${item}`, undefined, signal)
