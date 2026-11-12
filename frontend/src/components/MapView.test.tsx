// @vitest-environment jsdom
import type { ReactNode } from 'react'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useMapEvents } from 'react-leaflet'
import type { Geofence } from '../types/api'
import { MapView } from './MapView'

vi.mock('react-leaflet', () => ({
  MapContainer: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  Marker: () => null,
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
  useMap: () => ({ fitBounds: vi.fn(), setView: vi.fn() }),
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
})
