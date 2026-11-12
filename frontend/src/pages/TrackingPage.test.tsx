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
    selectedVehicleID,
    centerVehicleRequest,
    onGeofenceSelect,
    onMapClick,
  }: {
    geofences?: Geofence[]
    selectedVehicleID?: string
    centerVehicleRequest?: number
    onGeofenceSelect?: (geofence: Geofence) => void
    onMapClick?: (coordinate: [number, number]) => void
  }) => (
    <div>
      <span data-testid="selected-map-vehicle">{selectedVehicleID}</span>
      <span data-testid="map-center-request">{centerVehicleRequest}</span>
      {geofences.map((geofence) => (
        <button
          type="button"
          key={geofence.id}
          onClick={() => onGeofenceSelect?.(geofence)}
        >
          Select geofence {geofence.name}
        </button>
      ))}
      {onMapClick && geofences.map((geofence) => {
        const coordinate: [number, number] = geofence.id === 'geo-office'
          ? [12.971612345, 77.594698765]
          : [13.001234567, 77.601234567]
        return (
          <button
            type="button"
            key={`inside-${geofence.id}`}
            onClick={() => {
              onMapClick(coordinate)
              onGeofenceSelect?.(geofence)
            }}
          >
            Click inside {geofence.name}
          </button>
        )
      })}
      {onMapClick && (
        <button type="button" onClick={() => onMapClick([13.123456789, 77.987654321])}>
          Select outside map point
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
const secondVehicle: Vehicle = {
  ...vehicle,
  id: 'veh-2',
  vehicle_number: 'KA-02-CD-5678',
  status: 'inactive',
}

const firstGeofence: Geofence = {
  id: 'geo-office',
  name: 'Office Zone',
  category: 'restricted_zone',
  description: 'Staff-only area',
  coordinates: [
    [12.97, 77.593],
    [12.97, 77.597],
    [12.974, 77.597],
    [12.974, 77.593],
    [12.97, 77.593],
  ],
  created_at: '2025-01-15T10:00:00Z',
}

const secondGeofence: Geofence = {
  ...firstGeofence,
  id: 'geo-delivery',
  name: 'Delivery Zone',
  category: 'delivery_zone',
  description: 'Delivery route zone',
  coordinates: [
    [13, 77.6],
    [13, 77.604],
    [13.004, 77.604],
    [13.004, 77.6],
    [13, 77.6],
  ],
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
  it('synchronizes vehicle-list selection with the selected map marker', async () => {
    vi.mocked(api.vehicles).mockResolvedValue({
      vehicles: [vehicle, secondVehicle],
      time_ns: '1',
    })
    render(<TrackingPage />)

    fireEvent.click(await screen.findByRole('button', { name: /KA-02-CD-5678/ }))

    expect(screen.getByTestId('selected-map-vehicle').textContent).toBe(secondVehicle.id)
    expect(screen.getByTestId('map-center-request').textContent).toBe('1')
    expect(screen.getByRole('button', { name: /KA-02-CD-5678/ }).className).toContain('selected')
  })

  it('shows the clicked geofence details and switches them when another is selected', async () => {
    render(<TrackingPage />)

    fireEvent.click(await screen.findByRole('button', { name: 'Select geofence Office Zone' }))
    expect(await screen.findByText('Staff-only area')).toBeDefined()
    expect(screen.getAllByText('Latitude: 12.970000, Longitude: 77.593000')).toHaveLength(2)

    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    const selectDeliveryZone = await screen.findByRole('button', { name: 'Select geofence Delivery Zone' })
    fireEvent.click(selectDeliveryZone)

    expect(await screen.findByText('Delivery route zone')).toBeDefined()
    expect(screen.getAllByText('Latitude: 13.000000, Longitude: 77.600000')).toHaveLength(2)
    expect(screen.queryByText('Staff-only area')).toBeNull()
  })

  it('captures exact points inside either zone and outside zones while keeping the matching zone separate', async () => {
    render(<TrackingPage />)

    fireEvent.click(await screen.findByRole('button', { name: 'Report location' }))
    const latitude = screen.getByRole('spinbutton', { name: 'Latitude' }) as HTMLInputElement
    const longitude = screen.getByRole('spinbutton', { name: 'Longitude' }) as HTMLInputElement

    fireEvent.click(screen.getByRole('button', { name: 'Click inside Office Zone' }))
    expect(latitude.value).toBe('12.971612')
    expect(longitude.value).toBe('77.594699')
    expect(screen.getByText('Selected point is inside Office Zone (restricted_zone).')).toBeDefined()

    fireEvent.click(screen.getByRole('button', { name: 'Click inside Delivery Zone' }))
    expect(latitude.value).toBe('13.001235')
    expect(longitude.value).toBe('77.601235')
    expect(screen.getByText('Selected point is inside Delivery Zone (delivery_zone).')).toBeDefined()

    fireEvent.click(screen.getByRole('button', { name: 'Select outside map point' }))
    expect(latitude.value).toBe('13.123457')
    expect(longitude.value).toBe('77.987654')
    expect(screen.queryByText('Selected point is inside Delivery Zone (delivery_zone).')).toBeNull()
  })

  it('fills and submits vehicle coordinates from a map click, then refreshes the fleet', async () => {
    const updatedVehicle: Vehicle = {
      ...vehicle,
      current_location: {
        latitude: 13.123456789,
        longitude: 77.987654321,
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
    fireEvent.click(await screen.findByRole('button', { name: 'Select outside map point' }))

    const latitude = screen.getByRole('spinbutton', { name: 'Latitude' }) as HTMLInputElement
    const longitude = screen.getByRole('spinbutton', { name: 'Longitude' }) as HTMLInputElement
    expect(latitude.value).toBe('13.123457')
    expect(longitude.value).toBe('77.987654')

    fireEvent.click(screen.getByRole('button', { name: 'Update location' }))
    await waitFor(() => {
      expect(api.updateVehicleLocation).toHaveBeenCalledWith(expect.objectContaining({
        vehicle_id: vehicle.id,
        latitude: 13.123456789,
        longitude: 77.987654321,
      }))
    })
    expect(api.vehicles).toHaveBeenCalledTimes(2)
    expect(await screen.findByText('13.12346, 77.98765')).toBeDefined()
    expect(screen.getByText('Office Zone')).toBeDefined()
  })
})
