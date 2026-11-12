import type { Coordinate, Geofence } from '../types/api'

export type GeofenceCategoryFilter = Geofence['category'] | 'all'

export function filterGeofencesByCategory<T extends Pick<Geofence, 'category'>>(
  geofences: T[],
  category: GeofenceCategoryFilter,
): T[] {
  return category === 'all' ? geofences : geofences.filter((geofence) => geofence.category === category)
}

export function validatePolygon(points: Coordinate[]): string | null {
  if (points.length < 4) return 'Add at least four coordinate pairs, including the closing point.'
  for (const [latitude, longitude] of points) {
    if (!Number.isFinite(latitude) || latitude < -90 || latitude > 90) return 'Latitude must be between -90 and 90.'
    if (!Number.isFinite(longitude) || longitude < -180 || longitude > 180) return 'Longitude must be between -180 and 180.'
  }
  const first = points[0]
  const last = points[points.length - 1]
  if (first[0] !== last[0] || first[1] !== last[1]) return 'Close the polygon by repeating its first point at the end.'
  const unique = new Set(points.slice(0, -1).map(([lat, lng]) => `${lat},${lng}`))
  if (unique.size < 3) return 'A polygon needs at least three distinct vertices.'
  return null
}
