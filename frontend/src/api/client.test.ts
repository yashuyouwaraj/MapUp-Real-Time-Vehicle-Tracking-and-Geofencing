// @vitest-environment jsdom
import { AxiosError, AxiosHeaders } from 'axios'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, apiBaseURL, apiClient, websocketURL } from './client'

afterEach(() => {
  vi.restoreAllMocks()
})

describe('API URL configuration', () => {
  it('uses the relative REST proxy and root WebSocket route by default', () => {
    expect(apiBaseURL).toBe('/api')
    expect(websocketURL()).toBe('ws://localhost:3000/ws/alerts')
    expect(apiClient.defaults.withCredentials).toBe(true)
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
})
