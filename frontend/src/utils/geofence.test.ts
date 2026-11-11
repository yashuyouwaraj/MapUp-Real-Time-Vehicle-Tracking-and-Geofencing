import { describe, expect, it } from 'vitest'
import { validatePolygon } from './geofence'
import type { Coordinate } from '../types/api'

describe('validatePolygon', () => {
  it('accepts a closed polygon with valid latitude-longitude pairs', () => {
    const points: Coordinate[] = [[12, 77], [12, 78], [13, 78], [12, 77]]
    expect(validatePolygon(points)).toBeNull()
  })

  it('requires at least four pairs including the closing point', () => {
    expect(validatePolygon([[12, 77], [12, 78], [13, 78]])).toContain('four coordinate pairs')
  })

  it('rejects latitude and longitude values outside their ranges', () => {
    expect(validatePolygon([[91, 77], [12, 78], [13, 78], [91, 77]])).toContain('Latitude')
    expect(validatePolygon([[12, 181], [12, 78], [13, 78], [12, 181]])).toContain('Longitude')
  })

  it('requires the last pair to match the first pair', () => {
    expect(validatePolygon([[12, 77], [12, 78], [13, 78], [13, 77]])).toContain('Close the polygon')
  })
})
