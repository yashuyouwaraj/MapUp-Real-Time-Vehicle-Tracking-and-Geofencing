// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AppDataProvider, useAppData } from './AppDataContext'
import { loadNotificationReadIDs } from '../utils/notificationReadState'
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
  const {
    alerts,
    addAlert,
    notifications,
    markNotificationRead,
    markAllNotificationsRead,
    unreadNotificationCount,
  } = useAppData()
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
      <button onClick={() => markNotificationRead('event-1')}>Mark event read</button>
      <button onClick={markAllNotificationsRead}>Mark all read</button>
      <output aria-label="Alert count">{alerts.length}</output>
      <output aria-label="Event IDs">{alerts.map((item) => item.event_id).join(',')}</output>
      <output aria-label="Notification IDs">{notifications.map((item) => item.event_id).join(',')}</output>
      <output aria-label="Unread notification count">{unreadNotificationCount}</output>
    </>
  )
}

function emptyHistoryResponse() {
  return {
    alerts: [],
    total_count: 0,
    page: 1,
    limit: 100,
    total_pages: 0,
    has_previous: false,
    has_next: false,
    time_ns: '1',
  }
}

describe('AppDataProvider', () => {
  beforeEach(() => {
    sessionStorage.clear()
    vi.spyOn(api, 'alertHistory').mockResolvedValue(emptyHistoryResponse())
  })

  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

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

  it('deduplicates old event IDs while bounding the live session event list', () => {
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'Receive many' }))

    expect(screen.getByLabelText('Alert count').textContent).toBe('100')
    expect(screen.getByLabelText('Event IDs').textContent).not.toContain('event-0')

    fireEvent.click(screen.getByRole('button', { name: 'Replay oldest' }))
    expect(screen.getByLabelText('Event IDs').textContent?.split(',')[0]).toBe('event-500')

    fireEvent.click(screen.getByRole('button', { name: 'Replay recent' }))
    expect(screen.getByLabelText('Event IDs').textContent?.split(',')[0]).toBe('event-500')
    expect(screen.getByLabelText('Alert count').textContent).toBe('100')
  })

  it('hydrates recent history and ignores the same WebSocket event ID', async () => {
    vi.mocked(api.alertHistory).mockResolvedValue({
      ...emptyHistoryResponse(),
      alerts: [alert],
      total_count: 1,
      total_pages: 1,
    })
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)

    await waitFor(() => expect(screen.getByLabelText('Notification IDs').textContent).toBe('event-1'))
    fireEvent.click(screen.getByRole('button', { name: 'Receive event' }))

    expect(screen.getByLabelText('Notification IDs').textContent).toBe('event-1')
    expect(screen.getByLabelText('Unread notification count').textContent).toBe('1')
  })

  it('updates unread counts for one and all read notifications, including zero', async () => {
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'Receive event' }))
    fireEvent.click(screen.getByRole('button', { name: 'Receive distinct entry' }))
    expect(screen.getByLabelText('Unread notification count').textContent).toBe('2')

    fireEvent.click(screen.getByRole('button', { name: 'Mark event read' }))
    expect(screen.getByLabelText('Unread notification count').textContent).toBe('1')

    fireEvent.click(screen.getByRole('button', { name: 'Mark all read' }))
    expect(screen.getByLabelText('Unread notification count').textContent).toBe('0')
  })

  it('restores read state after the provider remounts on a page refresh', async () => {
    vi.mocked(api.alertHistory).mockResolvedValue({
      ...emptyHistoryResponse(),
      alerts: [alert],
      total_count: 1,
      total_pages: 1,
    })
    const firstRender = render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    await waitFor(() => expect(screen.getByLabelText('Notification IDs').textContent).toBe('event-1'))
    fireEvent.click(screen.getByRole('button', { name: 'Mark event read' }))
    expect(loadNotificationReadIDs().has('event-1')).toBe(true)
    firstRender.unmount()

    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    await waitFor(() => expect(screen.getByLabelText('Notification IDs').textContent).toBe('event-1'))
    expect(screen.getByLabelText('Unread notification count').textContent).toBe('0')
  })

  it('clears session events but preserves read IDs when the authenticated session ends', async () => {
    vi.mocked(api.alertHistory).mockResolvedValue({
      ...emptyHistoryResponse(),
      alerts: [alert],
      total_count: 1,
      total_pages: 1,
    })
    render(<AppDataProvider><AlertProbe /></AppDataProvider>)
    await waitFor(() => expect(screen.getByLabelText('Notification IDs').textContent).toBe('event-1'))
    fireEvent.click(screen.getByRole('button', { name: 'Mark event read' }))

    act(() => window.dispatchEvent(new Event('mapup:session-ended')))

    expect(screen.getByLabelText('Notification IDs').textContent).toBe('')
    expect(screen.getByLabelText('Unread notification count').textContent).toBe('0')
    await waitFor(() => expect(loadNotificationReadIDs().has('event-1')).toBe(true))
  })
})
