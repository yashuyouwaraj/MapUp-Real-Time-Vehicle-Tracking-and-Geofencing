// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import {
  clusterProjectedItems,
  createVehicleMarkerIcon,
  createVehicleShortIDs,
  vehicleColorForID,
  vehicleStatusClass,
} from './vehicleMarker'

describe('vehicle marker utilities', () => {
  it('assigns deterministic colors from vehicle IDs', () => {
    expect(vehicleColorForID('vehicle-123')).toBe(vehicleColorForID('vehicle-123'))
    expect(vehicleColorForID('vehicle-123')).not.toBe(vehicleColorForID('vehicle-124'))
  })

  it('creates distinct short labels when IDs share a suffix', () => {
    const labels = createVehicleShortIDs(['fleet-1234', 'vehicle-1234'])
    expect(labels.get('fleet-1234')).not.toBe(labels.get('vehicle-1234'))
  })

  it('keeps API statuses distinct without inventing offline states', () => {
    expect(vehicleStatusClass('active')).toBe('active')
    expect(vehicleStatusClass('inactive')).toBe('inactive')
    expect(vehicleStatusClass('unknown')).toBe('unknown')
  })

  it('adds selection, status, and safe labels to the marker icon', () => {
    const icon = createVehicleMarkerIcon({
      color: vehicleColorForID('vehicle-1'),
      label: '<1>',
      selected: true,
      status: 'inactive',
      showLabel: true,
    })

    expect(icon.options.className).toContain('selected')
    expect(icon.options.className).toContain('status-inactive')
    expect(icon.options.html).toContain('&lt;1&gt;')
    expect(icon.options.iconSize).toEqual([120, 32])
  })

  it('clusters nearby projected markers and separates them as zoom increases', () => {
    const atLowZoom = [
      { id: 'one', point: { x: 100, y: 100 } },
      { id: 'two', point: { x: 130, y: 100 } },
      { id: 'three', point: { x: 210, y: 100 } },
    ]
    expect(clusterProjectedItems(atLowZoom, 44).map((group) => group.map(({ id }) => id))).toEqual([
      ['one', 'two'],
      ['three'],
    ])

    const atHighZoom = atLowZoom.map(({ id, point }) => ({
      id,
      point: { x: point.x * 2, y: point.y * 2 },
    }))
    expect(clusterProjectedItems(atHighZoom, 44).map((group) => group.map(({ id }) => id))).toEqual([
      ['one'],
      ['two'],
      ['three'],
    ])
  })
})
