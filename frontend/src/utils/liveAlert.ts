import type { LiveAlert } from '../types/api'

export function isLiveAlert(value: unknown): value is LiveAlert {
  if (!value || typeof value !== 'object') return false
  const candidate = value as Partial<LiveAlert>
  return typeof candidate.event_id === 'string' &&
    (candidate.event_type === 'entry' || candidate.event_type === 'exit') &&
    typeof candidate.timestamp === 'string' &&
    !!candidate.vehicle && typeof candidate.vehicle.vehicle_id === 'string' &&
    typeof candidate.vehicle.vehicle_number === 'string' &&
    typeof candidate.vehicle.driver_name === 'string' &&
    !!candidate.geofence && typeof candidate.geofence.geofence_id === 'string' &&
    typeof candidate.geofence.geofence_name === 'string' &&
    typeof candidate.geofence.category === 'string' &&
    !!candidate.location && typeof candidate.location.latitude === 'number' &&
    typeof candidate.location.longitude === 'number'
}
