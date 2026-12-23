import { afterEach, expect, test, vi } from 'vitest'
import { ApiError, items, itemQuery } from './api'

const answer = (status: number, body: string) =>
  vi.stubGlobal('fetch', vi.fn(async () => new Response(body, { status })))
const failure = async () => (await items({}).catch((e: unknown) => e)) as ApiError
afterEach(() => vi.unstubAllGlobals())

test('a refused form says which fields are wrong', async () => {
  answer(400, '{"error":{"code":"invalid","message":"Look again.","request_id":"r1","fields":{"type":"Choose."}}}')
  const e = await failure()
  expect(e).toBeInstanceOf(ApiError)
  expect(e).toMatchObject({ code: 'invalid', message: 'Look again.', requestId: 'r1', fields: { type: 'Choose.' } })
})

test('an answer that is not ours gets a plain message', async () => {
  answer(502, '<html>Bad gateway</html>')
  expect((await failure()).message).toBe('The server did not answer properly. Try again.')
})

test('no connection gets a plain message', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch') }))
  expect(await failure()).toMatchObject({ code: 'offline', message: 'The wardrobe cannot be reached. Check your connection and try again.' })
})

test('leaving a page is not an error message', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => { throw new DOMException('gone', 'AbortError') }))
  expect((await failure()).name).toBe('AbortError')
})

test('filters become a query', () => {
  expect(itemQuery({ colour: ['navy', 'red'], type: [], retired: true })).toBe('?colour=navy%2Cred&retired=1')
  expect(itemQuery({})).toBe('')
})
