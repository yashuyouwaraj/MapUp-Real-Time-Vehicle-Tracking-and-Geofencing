import { describe, expect, it } from 'vitest'
import { violationTrend } from './dashboard'

describe('violationTrend', () => {
  it('keeps a single violation visible as one real daily count', () => {
    expect(violationTrend([{ timestamp: '2026-04-02T12:00:00Z' }])).toMatchObject([
      { count: 1 },
    ])
  })

  it('groups same-day records and orders sparse days chronologically', () => {
    const trend = violationTrend([
      { timestamp: '2026-04-03T12:00:00Z' },
      { timestamp: '2026-04-02T12:00:00Z' },
      { timestamp: '2026-04-02T15:00:00Z' },
    ])

    expect(trend.map(({ count }) => count)).toEqual([2, 1])
  })

  it('ignores invalid timestamps instead of inventing a chart bucket', () => {
    expect(violationTrend([{ timestamp: 'not-a-date' }])).toEqual([])
  })
})
