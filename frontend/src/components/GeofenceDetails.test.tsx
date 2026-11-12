// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { Geofence } from '../types/api'
import { GeofenceDetails } from './GeofenceDetails'

const firstGeofence: Geofence = {
  id: 'geo-office',
  name: 'Office Restricted Zone',
  category: 'restricted_zone',
  description: 'Staff-only area',
  coordinates: [
    [12.9716, 77.5946],
    [12.972, 77.595],
    [12.973, 77.594],
    [12.9716, 77.5946],
  ],
  created_at: '2025-01-15T10:00:00Z',
}

const secondGeofence: Geofence = {
  ...firstGeofence,
  id: 'geo-customer',
  name: 'Customer Area',
  category: 'customer_area',
  description: 'Customer collection point',
  coordinates: [
    [40.7128, -74.006],
    [40.713, -74.005],
    [40.7128, -74.006],
  ],
}

afterEach(cleanup)

describe('GeofenceDetails', () => {
  it('displays the selected geofence and every boundary point in latitude-longitude order', () => {
    render(<GeofenceDetails geofence={firstGeofence} />)

    expect(screen.getByText('restricted_zone')).toBeDefined()
    expect(screen.getByText('Staff-only area')).toBeDefined()
    expect(screen.getByText('Boundary coordinates (4)')).toBeDefined()
    expect(screen.getAllByText('Latitude: 12.971600, Longitude: 77.594600')).toHaveLength(2)
    expect(screen.getByText('Latitude: 12.972000, Longitude: 77.595000')).toBeDefined()
    expect(screen.getByText('Latitude: 12.973000, Longitude: 77.594000')).toBeDefined()
  })

  it('updates every displayed field when the selected geofence changes', () => {
    const { rerender } = render(<GeofenceDetails geofence={firstGeofence} />)
    rerender(<GeofenceDetails geofence={secondGeofence} />)

    expect(screen.getByText('customer_area')).toBeDefined()
    expect(screen.getByText('Customer collection point')).toBeDefined()
    expect(screen.getByText('Boundary coordinates (3)')).toBeDefined()
    expect(screen.getAllByText('Latitude: 40.712800, Longitude: -74.006000')).toHaveLength(2)
    expect(screen.queryByText('restricted_zone')).toBeNull()
    expect(screen.queryByText('Latitude: 12.971600, Longitude: 77.594600')).toBeNull()
  })
})
