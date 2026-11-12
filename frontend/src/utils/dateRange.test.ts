import { describe, expect, it } from 'vitest'
import { utcDateBoundary } from './dateRange'

describe('utcDateBoundary', () => {
  it('converts selected dates to inclusive UTC day boundaries', () => {
    expect(utcDateBoundary('2026-11-12', 'start')).toBe('2026-11-12T00:00:00Z')
    expect(utcDateBoundary('2026-11-12', 'end')).toBe('2026-11-12T23:59:59.999999Z')
  })

  it('preserves omitted dates and rejects malformed values', () => {
    expect(utcDateBoundary('', 'start')).toBeUndefined()
    expect(utcDateBoundary('2026-11-12T00:00:00Z', 'start')).toBeUndefined()
  })
})
