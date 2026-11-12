// @vitest-environment jsdom
import type { ReactNode } from 'react'
import type { DivIcon } from 'leaflet'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useMapEvents } from 'react-leaflet'
import type { Geofence, Vehicle } from '../types/api'
import { MapView, type MappedVehicle } from './MapView'

const mapState = vi.hoisted(() => ({
  fitBounds: vi.fn(),
  setView: vi.fn(),
  flyTo: vi.fn(),
  getZoom: vi.fn(() => 11),
  project: vi.fn((coordinate: [number, number]) => ({ x: coordinate[1], y: coordinate[0] })),
  unproject: vi.fn((point: { x: number; y: number }) => ({ lat: point.y, lng: point.x })),
}))

vi.mock('react-leaflet', () => ({
  MapContainer: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  Marker: ({
    children,
    eventHandlers,
    icon,
    title,
  }: {
    children?: ReactNode
    eventHandlers?: { click?: () => void }
    icon?: DivIcon
    title?: string
  }) => (
    <div data-icon-class={icon?.options.className}>
      <button type="button" aria-label={title ?? 'Map marker'} onClick={() => eventHandlers?.click?.()}>
        {title ?? 'Map marker'}
      </button>
      {children}
    </div>
  ),
  Polygon: ({
    children,
    eventHandlers,
    pathOptions,
  }: {
    children?: ReactNode
    eventHandlers?: { click?: (event: { latlng: { lat: number; lng: number } }) => void }
    pathOptions?: { bubblingMouseEvents?: boolean }
  }) => (
    <div>
      <button
        type="button"
        data-bubbling={pathOptions?.bubblingMouseEvents}
        onClick={() => eventHandlers?.click?.({ latlng: { lat: 12.971612345, lng: 77.594698765 } })}
      >
        Select polygon
      </button>
      {children}
    </div>
  ),
  Popup: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  TileLayer: () => null,
  useMap: () => mapState,
  useMapEvents: vi.fn(),
}))

const geofence: Geofence = {
  id: 'geo-office',
  name: 'Office Restricted Zone',
  category: 'restricted_zone',
  description: 'Staff-only area',
  coordinates: [[12.9716, 77.5946], [12.972, 77.595], [12.9716, 77.5946]],
  created_at: '2025-01-15T10:00:00Z',
}

afterEach(cleanup)
beforeEach(() => vi.clearAllMocks())

describe('MapView geofence selection', () => {
  it('passes the geofence that was clicked to the selection handler', () => {
    const onGeofenceSelect = vi.fn()
    render(<MapView geofences={[geofence]} onGeofenceSelect={onGeofenceSelect} />)

    fireEvent.click(screen.getByRole('button', { name: 'Select polygon' }))

    expect(onGeofenceSelect).toHaveBeenCalledExactlyOnceWith(geofence)
  })

  it('sends polygon click coordinates to location mode without relying on bubbling', () => {
    const onMapClick = vi.fn()
    const onGeofenceSelect = vi.fn()
    render(
      <MapView
        geofences={[geofence]}
        onMapClick={onMapClick}
        onGeofenceSelect={onGeofenceSelect}
      />,
    )

    const polygon = screen.getByRole('button', { name: 'Select polygon' })
    fireEvent.click(polygon)

    expect(onMapClick).toHaveBeenCalledExactlyOnceWith([12.971612345, 77.594698765])
    expect(onGeofenceSelect).toHaveBeenCalledExactlyOnceWith(geofence)
    expect(polygon.getAttribute('data-bubbling')).toBe('false')
  })

  it('passes map clicks to the location handler as latitude-longitude pairs', () => {
    const onMapClick = vi.fn()
    render(<MapView onMapClick={onMapClick} />)

    const clickHandler = vi.mocked(useMapEvents).mock.calls
      .map(([handlers]) => handlers.click)
      .find((handler) => handler !== undefined)
    expect(clickHandler).toBeDefined()
    clickHandler?.({ latlng: { lat: 12.9716, lng: 77.5946 } } as never)

    expect(onMapClick).toHaveBeenCalledExactlyOnceWith([12.9716, 77.5946])
  })

  it('selects vehicle markers and centers the map on list selection changes', () => {
    const vehicle: Vehicle = {
      id: 'vehicle-1',
      vehicle_number: 'KA-01-AB-1234',
      driver_name: 'Driver One',
      vehicle_type: 'van',
      phone: '',
      status: 'active',
      created_at: '2025-01-15T10:00:00Z',
      current_location: {
        latitude: 12.9716,
        longitude: 77.5946,
        timestamp: '2025-01-15T10:00:00Z',
      },
      current_geofences: [],
    }
    const mapped: MappedVehicle = { vehicle, location: vehicle.current_location! }
    const onVehicleSelect = vi.fn()
    const { rerender } = render(
      <MapView vehicles={[mapped]} onVehicleSelect={onVehicleSelect} />,
    )

    const marker = screen.getByText('Vehicle vehicle-1 (KA-01-AB-1234)')
    expect(marker.parentElement?.getAttribute('data-icon-class')).not.toContain('selected')
    expect(screen.getByText('Vehicle ID:')).toBeDefined()
    expect(screen.getByText('Status:')).toBeDefined()
    expect(screen.getByText('Last updated:')).toBeDefined()
    fireEvent.click(screen.getByRole('button', { name: 'Vehicle vehicle-1 (KA-01-AB-1234)' }))
    expect(onVehicleSelect).toHaveBeenCalledExactlyOnceWith(mapped)

    rerender(<MapView vehicles={[mapped]} selectedVehicleID={vehicle.id} onVehicleSelect={onVehicleSelect} />)
    expect(mapState.flyTo).toHaveBeenCalledWith(
      [12.9716, 77.5946],
      15,
      { animate: true, duration: 0.45 },
    )
    expect(marker.parentElement?.getAttribute('data-icon-class')).toContain('selected')
    rerender(<MapView vehicles={[mapped]} onVehicleSelect={onVehicleSelect} />)
    expect(marker.parentElement?.getAttribute('data-icon-class')).not.toContain('selected')
  })

  it('re-centers the same selected vehicle when the list requests it again', () => {
    const vehicle: Vehicle = {
      id: 'vehicle-1',
      vehicle_number: 'KA-01-AB-1234',
      driver_name: 'Driver One',
      vehicle_type: 'van',
      phone: '',
      status: 'active',
      created_at: '2025-01-15T10:00:00Z',
      current_location: {
        latitude: 12.9716,
        longitude: 77.5946,
        timestamp: '2025-01-15T10:00:00Z',
      },
      current_geofences: [],
    }
    const mapped: MappedVehicle = { vehicle, location: vehicle.current_location! }
    const { rerender } = render(
      <MapView vehicles={[mapped]} selectedVehicleID={vehicle.id} centerVehicleRequest={1} />,
    )
    rerender(
      <MapView vehicles={[mapped]} selectedVehicleID={vehicle.id} centerVehicleRequest={2} />,
    )

    expect(mapState.flyTo).toHaveBeenCalledTimes(2)
  })

  it('clusters nearby vehicles and zooms to their locations when the cluster is selected', () => {
    const vehicles: MappedVehicle[] = [
      ['vehicle-1', 12.9716, 77.5946],
      ['vehicle-2', 12.97161, 77.59461],
    ].map(([id, latitude, longitude]) => {
      const vehicle = {
        id: String(id),
        vehicle_number: `number-${id}`,
        driver_name: '',
        vehicle_type: 'van',
        phone: '',
        status: 'active',
        created_at: '2025-01-15T10:00:00Z',
        current_location: {
          latitude: Number(latitude),
          longitude: Number(longitude),
          timestamp: '2025-01-15T10:00:00Z',
        },
        current_geofences: [],
      } satisfies Vehicle
      return { vehicle, location: vehicle.current_location! }
    })
    const onVehicleSelect = vi.fn()
    render(<MapView vehicles={vehicles} onVehicleSelect={onVehicleSelect} />)

    fireEvent.click(screen.getByRole('button', { name: 'number-vehicle-1' }))
    expect(onVehicleSelect).toHaveBeenCalledExactlyOnceWith(vehicles[0])

    mapState.fitBounds.mockClear()
    fireEvent.click(screen.getByRole('button', { name: '2 vehicles clustered; activate to zoom in' }))
    expect(mapState.fitBounds).toHaveBeenCalledOnce()
  })
})
