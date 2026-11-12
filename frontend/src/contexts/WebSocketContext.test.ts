// @vitest-environment jsdom
import { createElement, StrictMode } from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { NotificationCenter } from '../components/NotificationCenter'
import { AppDataProvider } from './AppDataContext'
import { reconnectDelay, WebSocketProvider } from './WebSocketContext'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

beforeEach(() => {
  vi.spyOn(api, 'alertHistory').mockResolvedValue({
    alerts: [],
    total_count: 0,
    page: 1,
    limit: 100,
    total_pages: 0,
    has_previous: false,
    has_next: false,
    time_ns: '1',
  })
})

function stubWebCrypto() {
  let generation = 0
  const subtle = {
    generateKey: vi.fn(async () => {
      generation += 1
      return { privateKey: generation, publicKey: generation }
    }),
    exportKey: vi.fn(async (_format: string, key: number) =>
      new Uint8Array(65).fill(key).buffer),
    sign: vi.fn(async (_algorithm: unknown, key: number) =>
      new Uint8Array(64).fill(key).buffer),
  }
  vi.stubGlobal('crypto', { subtle })
  return subtle
}

function base64Url(bytes: Uint8Array): string {
  let binary = ''
  for (const byte of bytes) binary += String.fromCharCode(byte)
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

async function flushPromises() {
  for (let index = 0; index < 10; index += 1) await Promise.resolve()
}

describe('reconnectDelay', () => {
  it('uses exponential delays capped at thirty seconds', () => {
    expect(reconnectDelay(0)).toBe(1000)
    expect(reconnectDelay(1)).toBe(2000)
    expect(reconnectDelay(4)).toBe(16000)
    expect(reconnectDelay(5)).toBe(30000)
    expect(reconnectDelay(10)).toBe(30000)
  })
})

describe('WebSocketProvider', () => {
  it("does not open a socket for StrictMode's discarded effect", async () => {
    vi.useFakeTimers()
    stubWebCrypto()
    const constructSocket = vi.fn()
    const tickets = vi.spyOn(api, 'websocketTicket').mockResolvedValue({
      ticket: 'ticket-one',
      challenge: base64Url(new Uint8Array(32)),
      expires_in: 45,
      time_ns: '1',
    })

    class MockWebSocket {
      onopen: (() => void) | null = null
      onmessage: ((event: MessageEvent) => void) | null = null
      onerror: (() => void) | null = null
      onclose: (() => void) | null = null
      close = vi.fn()

      constructor(url: string, protocols?: string | string[]) {
        constructSocket(url, protocols)
      }
    }

    vi.stubGlobal('WebSocket', MockWebSocket)
    render(
      createElement(
        StrictMode,
        null,
        createElement(
          AppDataProvider,
          null,
          createElement(WebSocketProvider, null, createElement('div')),
        ),
      ),
    )

    expect(constructSocket).not.toHaveBeenCalled()
    await act(async () => {
      vi.runOnlyPendingTimers()
      await flushPromises()
    })
    expect(constructSocket).toHaveBeenCalledTimes(1)
    expect(tickets).toHaveBeenCalledOnce()
    expect(constructSocket).toHaveBeenCalledWith(
      'ws://localhost:3000/ws/alerts',
      [
        'mapup-alerts-v1',
        'mapup-ticket.ticket-one',
        `mapup-challenge.${base64Url(new Uint8Array(32))}`,
        `mapup-proof.${base64Url(new Uint8Array(64).fill(1))}`,
      ],
    )
    expect(tickets).toHaveBeenCalledWith(base64Url(new Uint8Array(65).fill(1)))
  })

  it('checks the session and requests a fresh ticket before reconnecting', async () => {
    vi.useFakeTimers()
    const subtle = stubWebCrypto()
    const sessions = vi.spyOn(api, 'session').mockResolvedValue({ authenticated: true, time_ns: '1' })
    const tickets = vi.spyOn(api, 'websocketTicket')
      .mockResolvedValueOnce({
        ticket: 'ticket-one',
        challenge: base64Url(new Uint8Array(32)),
        expires_in: 45,
        time_ns: '1',
      })
      .mockResolvedValueOnce({
        ticket: 'ticket-two',
        challenge: base64Url(new Uint8Array(32).fill(1)),
        expires_in: 45,
        time_ns: '2',
      })
    class MockWebSocket {
      onopen: (() => void) | null = null
      onmessage: ((event: MessageEvent) => void) | null = null
      onerror: (() => void) | null = null
      onclose: (() => void) | null = null
      close = vi.fn()

      constructor(_url: string, protocols?: string | string[]) {
        this.protocols = protocols
        sockets.push(this)
      }

      protocols?: string | string[]
    }
    const sockets: MockWebSocket[] = []

    vi.stubGlobal('WebSocket', MockWebSocket)
    render(
      createElement(
        AppDataProvider,
        null,
        createElement(WebSocketProvider, null, createElement('div')),
      ),
    )
    await act(async () => {
      vi.runOnlyPendingTimers()
      await flushPromises()
    })
    expect(sockets).toHaveLength(1)
    expect(sockets[0].protocols).toEqual([
      'mapup-alerts-v1',
      'mapup-ticket.ticket-one',
      `mapup-challenge.${base64Url(new Uint8Array(32))}`,
      `mapup-proof.${base64Url(new Uint8Array(64).fill(1))}`,
    ])

    await act(async () => {
      sockets[0].onopen?.()
      sockets[0].onclose?.()
      await flushPromises()
    })
    expect(sessions).toHaveBeenCalledOnce()

    await act(async () => {
      vi.advanceTimersByTime(reconnectDelay(0))
      await flushPromises()
    })
    expect(sockets).toHaveLength(2)
    expect(sockets[1].protocols).toEqual([
      'mapup-alerts-v1',
      'mapup-ticket.ticket-two',
      `mapup-challenge.${base64Url(new Uint8Array(32).fill(1))}`,
      `mapup-proof.${base64Url(new Uint8Array(64).fill(2))}`,
    ])
    expect(tickets).toHaveBeenCalledTimes(2)
    expect(subtle.generateKey).toHaveBeenCalledTimes(2)
    expect(tickets.mock.calls[0][0]).not.toBe(tickets.mock.calls[1][0])
  })

  it('disconnects and announces expiry instead of reconnecting without a session', async () => {
    vi.useFakeTimers()
    stubWebCrypto()
    const sessions = vi.spyOn(api, 'session').mockResolvedValue({ authenticated: false, time_ns: '1' })
    const tickets = vi.spyOn(api, 'websocketTicket').mockResolvedValue({
      ticket: 'ticket-one',
      challenge: base64Url(new Uint8Array(32)),
      expires_in: 45,
      time_ns: '1',
    })
    const dispatch = vi.spyOn(window, 'dispatchEvent')
    class MockWebSocket {
      onopen: (() => void) | null = null
      onmessage: ((event: MessageEvent) => void) | null = null
      onerror: (() => void) | null = null
      onclose: (() => void) | null = null
      close = vi.fn()

      constructor() {
        sockets.push(this)
      }
    }
    const sockets: MockWebSocket[] = []

    vi.stubGlobal('WebSocket', MockWebSocket)
    render(
      createElement(
        AppDataProvider,
        null,
        createElement(WebSocketProvider, null, createElement('div')),
      ),
    )
    await act(async () => {
      vi.runOnlyPendingTimers()
      await flushPromises()
    })
    expect(sockets).toHaveLength(1)

    await act(async () => {
      sockets[0].onclose?.()
      await flushPromises()
    })
    expect(sessions).toHaveBeenCalledOnce()
    expect(dispatch).toHaveBeenCalledWith(expect.objectContaining({ type: 'mapup:unauthorized' }))

    await act(async () => {
      vi.advanceTimersByTime(reconnectDelay(0))
      await flushPromises()
    })
    expect(sockets).toHaveLength(1)
    expect(tickets).toHaveBeenCalledOnce()
  })

  it('updates notification list and unread badge for new WebSocket events without duplicates', async () => {
    stubWebCrypto()
    vi.spyOn(api, 'websocketTicket').mockResolvedValue({
      ticket: 'ticket-one',
      challenge: base64Url(new Uint8Array(32)),
      expires_in: 45,
      time_ns: '1',
    })
    const sockets: MockWebSocket[] = []
    class MockWebSocket {
      onopen: (() => void) | null = null
      onmessage: ((event: MessageEvent) => void) | null = null
      onerror: (() => void) | null = null
      onclose: (() => void) | null = null
      close = vi.fn()

      constructor() {
        sockets.push(this)
      }
    }
    vi.stubGlobal('WebSocket', MockWebSocket)
    render(
      createElement(
        MemoryRouter,
        null,
        createElement(
          AppDataProvider,
          null,
          createElement(WebSocketProvider, null, createElement(NotificationCenter)),
        ),
      ),
    )
    await waitFor(() => expect(sockets).toHaveLength(1))
    const socket = sockets[0]
    expect(socket).toBeDefined()

    const event = {
      event_id: 'event-1',
      event_type: 'entry',
      timestamp: '2026-11-12T10:00:00Z',
      vehicle: { vehicle_id: 'vehicle-1', vehicle_number: 'V-1', driver_name: 'Driver' },
      geofence: { geofence_id: 'geo-1', geofence_name: 'Office Zone', category: 'restricted_zone' },
      location: { latitude: 12, longitude: 77 },
    }
    await act(async () => {
      socket?.onmessage?.({ data: JSON.stringify(event) } as MessageEvent)
    })
    expect(screen.getByRole('button', { name: 'Notifications (1 unread)' })).toBeDefined()

    await act(async () => {
      socket?.onmessage?.({ data: JSON.stringify(event) } as MessageEvent)
    })
    expect(screen.getByRole('button', { name: 'Notifications (1 unread)' })).toBeDefined()

    fireEvent.click(screen.getByRole('button', { name: 'Notifications (1 unread)' }))
    expect(await screen.findByText('Office Zone')).toBeDefined()
    expect(screen.getByText('V-1 · Entry')).toBeDefined()
  })
})
