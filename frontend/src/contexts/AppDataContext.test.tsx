// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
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
  const receiveMany = () => {
    for (let index = 0; index <= 500; index += 1) {
      addAlert({ ...alert, event_id: `event-${index}` })
    }
  }
  return (
    <>
      <button onClick={() => addAlert(alert)}>Receive event</button>
      <button onClick={() => addAlert({ ...alert })}>Receive duplicate</button>
      <button onClick={() => addAlert({ ...alert, event_id: 'event-2' })}>Receive distinct entry</button>
      <button onClick={receiveMany}>Receive many</button>
      <button onClick={() => addAlert({ ...alert, event_id: 'event-0' })}>Replay oldest</button>
      <button onClick={() => addAlert({ ...alert, event_id: 'event-500' })}>Replay recent</button>
      <output aria-label="Alert count">{alerts.length}</output>
      <output aria-label="Event IDs">{alerts.map((item) => item.event_id).join(',')}</output>
    </>
  )
}

describe('AppDataProvider', () => {
  afterEach(cleanup)

  it('deduplicates replayed event IDs', () => {
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'Receive event' }))
    fireEvent.click(screen.getByRole('button', { name: 'Receive duplicate' }))
    expect(screen.getByLabelText('Alert count').textContent).toBe('1')
  })

  it('keeps distinct event IDs for repeated event types', () => {
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'Receive event' }))
    fireEvent.click(screen.getByRole('button', { name: 'Receive event' }))
    expect(screen.getByLabelText('Event IDs').textContent).toBe('event-1')

    fireEvent.click(screen.getByRole('button', { name: 'Receive distinct entry' }))
    expect(screen.getByLabelText('Event IDs').textContent).toBe('event-2,event-1')
    expect(screen.getByLabelText('Alert count').textContent).toBe('2')
  })

  it('bounds remembered IDs while preserving recent deduplication and the display limit', () => {
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'Receive many' }))

    expect(screen.getByLabelText('Alert count').textContent).toBe('100')
    expect(screen.getByLabelText('Event IDs').textContent).not.toContain('event-0')

    fireEvent.click(screen.getByRole('button', { name: 'Replay oldest' }))
    expect(screen.getByLabelText('Event IDs').textContent?.split(',')[0]).toBe('event-0')

    fireEvent.click(screen.getByRole('button', { name: 'Replay recent' }))
    expect(screen.getByLabelText('Event IDs').textContent?.split(',')[0]).toBe('event-0')
    expect(screen.getByLabelText('Alert count').textContent).toBe('100')
  })
})
