// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AppDataProvider } from '../contexts/AppDataContext'
import type { AlertRule, UpdateAlertStatusResponse } from '../types/api'
import AlertsPage from './AlertsPage'

const ruleID = 'rule_00000000-0000-0000-0000-000000000001'

function makeRule(status: AlertRule['status']): AlertRule {
  return {
    alert_id: ruleID,
    geofence_id: 'geo_test',
    geofence_name: 'Test zone',
    vehicle_id: null,
    vehicle_number: null,
    event_type: 'both',
    status,
    created_at: '2026-11-12T10:00:00Z',
  }
}

function renderAlertsPage() {
  return render(<AppDataProvider><AlertsPage /></AppDataProvider>)
}

function mockAlertPage(status: AlertRule['status']) {
  vi.spyOn(api, 'alertRules').mockResolvedValue({ alerts: [makeRule(status)], time_ns: '1' })
  vi.spyOn(api, 'geofences').mockResolvedValue({ geofences: [], time_ns: '1' })
  vi.spyOn(api, 'vehicles').mockResolvedValue({ vehicles: [], time_ns: '1' })
  vi.spyOn(api, 'alertHistory').mockResolvedValue({
    alerts: [],
    total_count: 0,
    page: 1,
    limit: 25,
    total_pages: 0,
    has_previous: false,
    has_next: false,
    time_ns: '1',
  })
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('alert-rule status controls', () => {
  it('shows API rule and persisted event totals instead of treating rules as notifications', async () => {
    mockAlertPage('active')
    vi.mocked(api.alertRules).mockResolvedValue({
      alerts: [
        makeRule('active'),
        { ...makeRule('inactive'), alert_id: 'rule_00000000-0000-0000-0000-000000000002' },
      ],
      time_ns: '1',
    })
    vi.mocked(api.alertHistory).mockResolvedValue({
      alerts: [{
        event_id: 'event-1',
        event_type: 'entry',
        timestamp: '2026-11-12T10:00:00Z',
        vehicle: { vehicle_id: 'vehicle-1', vehicle_number: 'V-1', driver_name: 'Driver' },
        geofence: { geofence_id: 'geo-1', geofence_name: 'Test zone', category: 'restricted_zone' },
        location: { latitude: 12, longitude: 77 },
      }],
      total_count: 4,
      page: 1,
      limit: 25,
      total_pages: 1,
      has_previous: false,
      has_next: false,
      time_ns: '1',
    })
    renderAlertsPage()

    expect(await screen.findByText('2 rules returned by the API')).toBeDefined()
    expect(screen.getByText('4 matching persisted alerts · newest first')).toBeDefined()
    expect(screen.getByText('0 session events')).toBeDefined()
  })

  it('shows pending state and refreshes the rule after a successful update', async () => {
    let status: AlertRule['status'] = 'active'
    mockAlertPage(status)
    vi.mocked(api.alertRules).mockImplementation(async () => ({
      alerts: [makeRule(status)],
      time_ns: '1',
    }))

    let completeUpdate: (() => void) | undefined
    const update = vi.spyOn(api, 'updateAlertStatus').mockImplementation((id, nextStatus) =>
      new Promise<UpdateAlertStatusResponse>((resolve) => {
        completeUpdate = () => {
          status = nextStatus
          resolve({ alert_id: id, status: nextStatus, time_ns: '1' })
        }
      }),
    )

    renderAlertsPage()
    fireEvent.click(await screen.findByRole('button', { name: 'Deactivate' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(ruleID, 'inactive'))

    const pendingButton = screen.getByRole('button', { name: 'Saving…' })
    expect((pendingButton as HTMLButtonElement).disabled).toBe(true)
    completeUpdate?.()

    await screen.findByRole('button', { name: 'Activate' })
    expect(update).toHaveBeenCalledTimes(1)
  })

  it('shows update errors and leaves the existing status control available', async () => {
    mockAlertPage('active')
    vi.spyOn(api, 'updateAlertStatus').mockRejectedValue(new Error('status update denied'))

    renderAlertsPage()
    fireEvent.click(await screen.findByRole('button', { name: 'Deactivate' }))

    await screen.findByText('status update denied')
    expect(screen.getByRole('button', { name: 'Deactivate' }).hasAttribute('disabled')).toBe(false)
  })
})
