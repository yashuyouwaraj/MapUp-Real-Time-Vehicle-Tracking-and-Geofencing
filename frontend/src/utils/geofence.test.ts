import { describe, expect, it } from 'vitest'
import { filterGeofencesByCategory, validatePolygon } from './geofence'
import type { Coordinate } from '../types/api'

describe('validatePolygon', () => {
  it('accepts a closed polygon with valid latitude-longitude pairs', () => {
    const points: Coordinate[] = [[12, 77], [12, 78], [13, 78], [12, 77]]
    expect(validatePolygon(points)).toBeNull()
  })

  describe('filterGeofencesByCategory', () => {
    const geofences = [
      { id: 'geo_1', category: 'delivery_zone' },
      { id: 'geo_2', category: 'restricted_zone' },
    ] as const

    it('returns all or only the selected category', () => {
      expect(filterGeofencesByCategory([...geofences], 'all')).toHaveLength(2)
      expect(filterGeofencesByCategory([...geofences], 'restricted_zone').map((item) => item.id))
        .toEqual(['geo_2'])
    })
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
