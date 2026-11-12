// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import type { AlertHistoryEvent } from '../types/api'
import { AppDataProvider } from '../contexts/AppDataContext'
import { NotificationCenter } from './NotificationCenter'

const firstEvent: AlertHistoryEvent = {
  event_id: 'event-1',
  event_type: 'entry',
  timestamp: '2026-11-12T10:00:00Z',
  vehicle: { vehicle_id: 'vehicle-1', vehicle_number: 'KA-01-AB-1234', driver_name: 'Driver One' },
  geofence: { geofence_id: 'geo-1', geofence_name: 'Office Zone', category: 'restricted_zone' },
  location: { latitude: 12.9716, longitude: 77.5946 },
}
const secondEvent: AlertHistoryEvent = {
  ...firstEvent,
  event_id: 'event-2',
  event_type: 'exit',
  vehicle: { ...firstEvent.vehicle, vehicle_id: 'vehicle-2', vehicle_number: 'KA-02-CD-5678' },
  geofence: { ...firstEvent.geofence, geofence_name: 'Delivery Zone' },
}

function historyResponse(alerts: AlertHistoryEvent[]) {
  return {
    alerts,
    total_count: alerts.length,
    page: 1,
    limit: 100,
    total_pages: alerts.length > 0 ? 1 : 0,
    has_previous: false,
    has_next: false,
    time_ns: '1',
  }
}

function CurrentRoute() {
  const location = useLocation()
  return <output aria-label="Current route">{location.pathname}</output>
}

function renderNotificationCenter(events: AlertHistoryEvent[] = [firstEvent, secondEvent]) {
  vi.spyOn(api, 'alertHistory').mockResolvedValue(historyResponse(events))
  return render(
    <MemoryRouter initialEntries={['/']}>
      <AppDataProvider>
        <NotificationCenter />
        <CurrentRoute />
      </AppDataProvider>
    </MemoryRouter>,
  )
}

describe('NotificationCenter', () => {
  beforeEach(() => sessionStorage.clear())
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('opens, displays event details, and closes with Escape or an outside click', async () => {
    renderNotificationCenter()
    const bell = await screen.findByRole('button', { name: 'Notifications (2 unread)' })
    fireEvent.click(bell)

    expect(screen.getByRole('dialog', { name: 'Notifications' })).toBeDefined()
    expect(screen.getByText('KA-01-AB-1234 · Entry')).toBeDefined()
    expect(screen.getByText('Office Zone')).toBeDefined()
    expect(screen.getAllByText(/2026/)).toHaveLength(2)

    fireEvent.keyDown(screen.getByRole('dialog', { name: 'Notifications' }), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Notifications' })).toBeNull())

    fireEvent.click(await screen.findByRole('button', { name: 'Notifications (2 unread)' }))
    const backdrop = document.querySelector('.MuiBackdrop-root')
    expect(backdrop).not.toBeNull()
    fireEvent.click(backdrop as Element)
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Notifications' })).toBeNull())
  })

  it('marks a notification read, updates the badge, and navigates to alert history', async () => {
    renderNotificationCenter()
    fireEvent.click(await screen.findByRole('button', { name: 'Notifications (2 unread)' }))

    fireEvent.click(screen.getByRole('button', {
      name: 'Unread entry event for KA-01-AB-1234 at Office Zone',
    }))

    expect(screen.getByLabelText('Current route').textContent).toBe('/alerts')
    expect(screen.getByRole('button', { name: 'Notifications (1 unread)' })).toBeDefined()
  })

  it('marks all notifications read and hides the badge at zero', async () => {
    renderNotificationCenter()
    fireEvent.click(await screen.findByRole('button', { name: 'Notifications (2 unread)' }))
    fireEvent.click(screen.getByRole('button', { name: 'Mark all as read' }))

    expect(screen.getByText('All caught up')).toBeDefined()
    expect(screen.getByText('No unread notifications')).toBeDefined()
    expect(screen.queryByRole('button', { name: /entry event for KA-01-AB-1234/ })).toBeNull()
    fireEvent.keyDown(screen.getByRole('dialog', { name: 'Notifications' }), { key: 'Escape' })
    expect(await screen.findByRole('button', { name: 'Notifications' })).toBeDefined()
  })

  it('only displays unread notifications and keeps them newest-first', async () => {
    sessionStorage.setItem('mapup.notification-read-state.v1', JSON.stringify(['event-1']))
    renderNotificationCenter()
    fireEvent.click(await screen.findByRole('button', { name: 'Notifications (1 unread)' }))

    expect(screen.queryByText('KA-01-AB-1234 · Entry')).toBeNull()
    expect(screen.getByText('KA-02-CD-5678 · Exit')).toBeDefined()
  })

  it('keeps older unread notifications available in a scrollable list', async () => {
    const events = Array.from({ length: 10 }, (_, index) => ({
      ...firstEvent,
      event_id: `event-${index}`,
      vehicle: { ...firstEvent.vehicle, vehicle_number: `Vehicle ${index}` },
      timestamp: new Date(Date.UTC(2026, 10, 12, 10, index)).toISOString(),
    }))
    renderNotificationCenter(events)
    fireEvent.click(await screen.findByRole('button', { name: 'Notifications (10 unread)' }))

    const list = screen.getByRole('list')
    const items = screen.getAllByRole('button', { name: /^Unread/ })
    expect(list.className).toContain('notification-list')
    expect(items).toHaveLength(10)
    expect(items[0].getAttribute('aria-label')).toContain('Vehicle 9')
  })

  it('shows a useful empty state when history and live notifications are empty', async () => {
    renderNotificationCenter([])
    fireEvent.click(await screen.findByRole('button', { name: 'Notifications' }))

    expect(await screen.findByText('No geofence notifications')).toBeDefined()
    expect(screen.getByText('New entry and exit events will appear here.')).toBeDefined()
  })
})
