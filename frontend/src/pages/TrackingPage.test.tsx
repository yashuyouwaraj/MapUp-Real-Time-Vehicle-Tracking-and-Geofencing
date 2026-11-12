// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import type { Geofence, Vehicle } from '../types/api'
import TrackingPage from './TrackingPage'

vi.mock('../api/client', () => ({
  api: {
    vehicles: vi.fn(),
    geofences: vi.fn(),
    updateVehicleLocation: vi.fn(),
  },
  getErrorMessage: (error: unknown) => error instanceof Error ? error.message : 'Unexpected error',
}))

vi.mock('../hooks/useApiRecovery', () => ({ useApiRecovery: () => false }))

vi.mock('../components/MapView', () => ({
  MapView: ({
    geofences = [],
    onGeofenceSelect,
    onMapClick,
  }: {
    geofences?: Geofence[]
    onGeofenceSelect?: (geofence: Geofence) => void
    onMapClick?: (coordinate: [number, number]) => void
  }) => (
    <div>
      {geofences.map((geofence) => (
        <button
          type="button"
          key={geofence.id}
          onClick={() => onGeofenceSelect?.(geofence)}
        >
          Select {geofence.name}
        </button>
      ))}
      {onMapClick && (
        <button type="button" onClick={() => onMapClick([12.9716, 77.5946])}>
          Select map point
        </button>
      )}
    </div>
  ),
}))

const vehicle: Vehicle = {
  id: 'veh-1',
  vehicle_number: 'KA-01-AB-1234',
  driver_name: 'Driver One',
  vehicle_type: 'van',
  phone: '',
  status: 'active',
  created_at: '2025-01-15T10:00:00Z',
  current_location: null,
  current_geofences: [],
}

const firstGeofence: Geofence = {
  id: 'geo-office',
  name: 'Office Restricted Zone',
  category: 'restricted_zone',
  description: 'Staff-only area',
  coordinates: [[12.9716, 77.5946], [12.972, 77.595], [12.9716, 77.5946]],
  created_at: '2025-01-15T10:00:00Z',
}

const secondGeofence: Geofence = {
  ...firstGeofence,
  id: 'geo-customer',
  name: 'Customer Area',
  category: 'customer_area',
  description: 'Customer collection point',
  coordinates: [[40.7128, -74.006], [40.713, -74.005], [40.7128, -74.006]],
}

afterEach(cleanup)

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(api.vehicles).mockResolvedValue({
    vehicles: [vehicle],
    time_ns: '1',
  })
  vi.mocked(api.geofences).mockResolvedValue({
    geofences: [firstGeofence, secondGeofence],
    time_ns: '1',
  })
  vi.mocked(api.updateVehicleLocation).mockResolvedValue({
    vehicle_id: vehicle.id,
    location_updated: true,
    current_geofences: [],
    time_ns: '1',
  })
})

describe('TrackingPage map selection', () => {
  it('shows the clicked geofence details and switches them when another is selected', async () => {
    render(<TrackingPage />)

    fireEvent.click(await screen.findByRole('button', { name: 'Select Office Restricted Zone' }))
    expect(await screen.findByText('Staff-only area')).toBeDefined()
    expect(screen.getAllByText('Latitude: 12.971600, Longitude: 77.594600')).toHaveLength(2)

    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    const selectCustomerArea = await screen.findByRole('button', { name: 'Select Customer Area' })
    fireEvent.click(selectCustomerArea)

    expect(await screen.findByText('Customer collection point')).toBeDefined()
    expect(screen.getAllByText('Latitude: 40.712800, Longitude: -74.006000')).toHaveLength(2)
    expect(screen.queryByText('Staff-only area')).toBeNull()
  })

  it('fills and submits vehicle coordinates from a map click, then refreshes the fleet', async () => {
    const updatedVehicle: Vehicle = {
      ...vehicle,
      current_location: {
        latitude: 12.9716,
        longitude: 77.5946,
        timestamp: '2025-01-15T10:01:00Z',
      },
      current_geofences: [{
        geofence_id: firstGeofence.id,
        geofence_name: firstGeofence.name,
        category: firstGeofence.category,
      }],
    }
    vi.mocked(api.geofences).mockResolvedValue({ geofences: [], time_ns: '1' })
    vi.mocked(api.vehicles)
      .mockResolvedValueOnce({ vehicles: [vehicle], time_ns: '1' })
      .mockResolvedValueOnce({ vehicles: [updatedVehicle], time_ns: '2' })
    render(<TrackingPage />)

    fireEvent.click(await screen.findByRole('button', { name: 'Report location' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Select map point' }))

    const latitude = screen.getByRole('spinbutton', { name: 'Latitude' }) as HTMLInputElement
    const longitude = screen.getByRole('spinbutton', { name: 'Longitude' }) as HTMLInputElement
    expect(latitude.value).toBe('12.971600')
    expect(longitude.value).toBe('77.594600')

    fireEvent.click(screen.getByRole('button', { name: 'Update location' }))
    await waitFor(() => {
      expect(api.updateVehicleLocation).toHaveBeenCalledWith(expect.objectContaining({
        vehicle_id: vehicle.id,
        latitude: 12.9716,
        longitude: 77.5946,
      }))
    })
    expect(api.vehicles).toHaveBeenCalledTimes(2)
    expect(await screen.findByText('12.97160, 77.59460')).toBeDefined()
    expect(screen.getByText('Office Restricted Zone')).toBeDefined()
  })
})
