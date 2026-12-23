import { expect, test } from 'vitest'
import { fitWithin } from './shrink'

test.each([
  [4000, 3000, 2000, 1500],
  [3000, 4000, 1500, 2000],
  [2000, 100, 2000, 100],
  [300, 200, 300, 200],
  [9000, 1, 2000, 1],
])('%i x %i becomes %i x %i', (w, h, outW, outH) => {
  expect(fitWithin(w, h, 2000)).toEqual([outW, outH])
})
