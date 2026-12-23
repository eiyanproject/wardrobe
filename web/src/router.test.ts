import { expect, test } from 'vitest'
import { match } from './router'

test('finds the values in an address', () => {
  expect(match('/items/:id', '/items/3')).toEqual({ id: '3' })
  expect(match('/wardrobe', '/wardrobe/')).toEqual({})
  expect(match('/', '/')).toEqual({})
})

test('other addresses do not match', () => {
  expect(match('/items/:id', '/items')).toBeNull()
  expect(match('/items/:id', '/items/3/edit')).toBeNull()
  expect(match('/', '/wardrobe')).toBeNull()
})
