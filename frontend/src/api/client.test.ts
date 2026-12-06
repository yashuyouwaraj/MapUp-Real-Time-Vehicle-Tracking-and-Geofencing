// @vitest-environment jsdom
import { AxiosError, AxiosHeaders } from 'axios'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, apiBaseURL, apiClient, websocketURL } from './client'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllEnvs()
})

describe('API URL configuration', () => {
  it('uses the relative REST proxy and root WebSocket route by default', () => {
    expect(apiBaseURL).toBe('/api')
    expect(websocketURL()).toBe('ws://localhost:3000/ws/alerts')
    expect(apiClient.defaults.withCredentials).toBe(true)
  })

  it('uses the configured direct WebSocket endpoint independently of the REST proxy', () => {
    vi.stubEnv('VITE_WEBSOCKET_URL', 'wss://mapup-backend-nr59.onrender.com/ws/alerts')

    expect(apiBaseURL).toBe('/api')
    expect(websocketURL()).toBe('wss://mapup-backend-nr59.onrender.com/ws/alerts')
  })

  it('requests a fresh WebSocket ticket through the authenticated REST client', async () => {
    const request = vi.spyOn(apiClient, 'post').mockResolvedValue({
      data: {
        ticket: 'one-use-ticket',
        challenge: 'challenge',
        expires_in: 45,
        time_ns: '1',
      },
      status: 200,
      statusText: 'OK',
      headers: new AxiosHeaders(),
      config: { headers: new AxiosHeaders() },
    })

    await expect(api.websocketTicket('public-key')).resolves.toEqual({
      ticket: 'one-use-ticket',
      challenge: 'challenge',
      expires_in: 45,
      time_ns: '1',
    })
    expect(request).toHaveBeenCalledWith('/auth/ws-ticket', { public_key: 'public-key' })
  })

  it('submits registration credentials to the public registration endpoint', async () => {
    const request = vi.spyOn(apiClient, 'post').mockResolvedValue({
      data: { status: 'registered', time_ns: '1' },
    })
    const input = {
      username: 'fleet_one',
      email: 'one@example.com',
      password: 'correct horse battery',
      confirm_password: 'correct horse battery',
    }

    await expect(api.register(input)).resolves.toEqual({ status: 'registered', time_ns: '1' })
    expect(request).toHaveBeenCalledWith('/auth/register', input)
  })

  it('sends geofence boundary coordinates unchanged in latitude-longitude order', async () => {
    const request = vi.spyOn(apiClient, 'post').mockResolvedValue({
      data: { id: 'geo_1', name: 'Test zone', status: 'active', time_ns: '1' },
    })
    const input = {
      name: 'Test zone',
      description: 'Coordinate order test',
      category: 'delivery_zone' as const,
      coordinates: [
        [37.7749, -122.4194],
        [37.7849, -122.4194],
        [37.7849, -122.4094],
        [37.7749, -122.4194],
      ] as [number, number][],
    }

    await api.createGeofence(input)

    expect(request).toHaveBeenCalledWith('/geofences', input)
  })

  it('retries transient GET failures and returns the successful response', async () => {
    const request = vi.spyOn(apiClient, 'get')
    const failure = new AxiosError('Bad Gateway', AxiosError.ERR_BAD_RESPONSE, undefined, undefined, {
      data: 'Bad Gateway',
      status: 502,
      statusText: 'Bad Gateway',
      headers: new AxiosHeaders(),
      config: { headers: new AxiosHeaders() },
    })
    request.mockRejectedValueOnce(failure)
    request.mockResolvedValueOnce({ data: { vehicles: [], time_ns: '1' } })

    await expect(api.vehicles()).resolves.toEqual({ vehicles: [], time_ns: '1' })
    expect(request).toHaveBeenCalledTimes(2)
  })

  it('does not retry client errors', async () => {
    const request = vi.spyOn(apiClient, 'get')
    const failure = new AxiosError('Bad Request', AxiosError.ERR_BAD_REQUEST, undefined, undefined, {
      data: 'Bad Request',
      status: 400,
      statusText: 'Bad Request',
      headers: new AxiosHeaders(),
      config: { headers: new AxiosHeaders() },
    })
    request.mockRejectedValue(failure)

    await expect(api.vehicles()).rejects.toBe(failure)
    expect(request).toHaveBeenCalledTimes(1)
  })

  it('does not retry liveness checks', async () => {
    const request = vi.spyOn(apiClient, 'get').mockRejectedValue(new Error('offline'))

    await expect(api.health()).rejects.toThrow('offline')
    expect(request).toHaveBeenCalledTimes(1)
  })

  it('shares an in-flight GET instead of issuing duplicate requests', async () => {
    const request = vi.spyOn(apiClient, 'get')
      .mockResolvedValue({ data: { vehicles: [], time_ns: '1' } })

    await Promise.all([api.vehicles(), api.vehicles()])

    expect(request).toHaveBeenCalledTimes(1)
  })

  it('sends alert-rule filters and updates rule status through the documented API', async () => {
    const request = vi.spyOn(apiClient, 'get').mockResolvedValue({
      data: { alerts: [], time_ns: '1' },
    })
    const patch = vi.spyOn(apiClient, 'patch').mockResolvedValue({
      data: { alert_id: 'rule_1', status: 'inactive', time_ns: '2' },
    })

    await api.alertRules({ geofence_id: 'geo_1', event_type: 'entry' })
    await api.updateAlertStatus('rule_1', 'inactive')

    expect(request).toHaveBeenCalledWith('/alerts', {
      params: { geofence_id: 'geo_1', vehicle_id: undefined, event_type: 'entry' },
    })
    expect(patch).toHaveBeenCalledWith('/alerts/rule_1/status', { status: 'inactive' })
  })

  it('updates vehicle status through the vehicle status endpoint', async () => {
    const patch = vi.spyOn(apiClient, 'patch').mockResolvedValue({
      data: { id: 'veh_1', status: 'inactive', time_ns: '2' },
    })

    await api.updateVehicleStatus('veh_1', 'inactive')

    expect(patch).toHaveBeenCalledWith('/vehicles/veh_1/status', { status: 'inactive' })
  })

  it('requests persisted alert history with date and pagination filters', async () => {
    const request = vi.spyOn(apiClient, 'get').mockResolvedValue({
      data: { alerts: [], total_count: 0, page: 2, limit: 25, total_pages: 0, has_previous: true, has_next: false, time_ns: '1' },
    })

    await api.alertHistory({ event_type: 'exit', start_date: '2025-01-01T00:00:00Z', page: 2, limit: 25 })

    expect(request).toHaveBeenCalledWith('/alerts/history', {
      params: {
        vehicle_id: undefined,
        geofence_id: undefined,
        event_type: 'exit',
        start_date: '2025-01-01T00:00:00Z',
        end_date: undefined,
        page: 2,
        limit: 25,
      },
    })
  })
})
