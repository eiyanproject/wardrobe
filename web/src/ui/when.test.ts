import { expect, test } from 'vitest'
import { when } from './when'

test.each([
  ['2026-03-01', '2026-03-01', 'today'],
  ['2026-02-28', '2026-03-01', 'yesterday'],
  ['2026-02-27', '2026-03-01', 'on 27 February'],
  ['2025-12-31', '2026-03-01', 'on 31 December 2025'],
])('%s seen on %s is %s', (day, today, said) => expect(when(day, today)).toBe(said))
