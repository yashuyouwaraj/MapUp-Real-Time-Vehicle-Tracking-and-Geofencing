// @vitest-environment jsdom
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { AppDataProvider, useAppData } from './AppDataContext'
import type { LiveAlert } from '../types/api'

const alert: LiveAlert = {
  event_id: 'event-1',
  event_type: 'entry',
  timestamp: '2025-01-15T09:15:00Z',
  vehicle: { vehicle_id: 'vehicle-1', vehicle_number: 'V-1', driver_name: 'Driver' },
  geofence: { geofence_id: 'geofence-1', geofence_name: 'Zone', category: 'delivery_zone' },
  location: { latitude: 12, longitude: 77 },
}

function AlertProbe() {
  const { alerts, addAlert } = useAppData()
  return (
    <>
      <button onClick={() => addAlert(alert)}>Receive event</button>
      <button onClick={() => addAlert({ ...alert })}>Receive duplicate</button>
      <output>{alerts.length}</output>
    </>
  )
}

describe('AppDataProvider', () => {
  it('deduplicates replayed event IDs', () => {
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'Receive event' }))
    fireEvent.click(screen.getByRole('button', { name: 'Receive duplicate' }))
    expect(screen.getByText('1').tagName).toBe('OUTPUT')
  })
})
