// @vitest-environment jsdom
import { createElement, StrictMode } from 'react'
import { act, render } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AppDataProvider } from './AppDataContext'
import { reconnectDelay, WebSocketProvider } from './WebSocketContext'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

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
    const constructSocket = vi.fn()

    class MockWebSocket {
      onopen: (() => void) | null = null
      onmessage: ((event: MessageEvent) => void) | null = null
      onerror: (() => void) | null = null
      onclose: (() => void) | null = null
      close = vi.fn()

      constructor(url: string) {
        constructSocket(url)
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
    })
    expect(constructSocket).toHaveBeenCalledTimes(1)
  })

  it('checks the cookie session before reconnecting after a socket closes', async () => {
    vi.useFakeTimers()
    const sessions = vi.spyOn(api, 'session').mockResolvedValue({ authenticated: true, time_ns: '1' })
    const sockets: Array<{ onopen: (() => void) | null; onclose: (() => void) | null }> = []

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
        AppDataProvider,
        null,
        createElement(WebSocketProvider, null, createElement('div')),
      ),
    )
    await act(async () => {
      vi.runOnlyPendingTimers()
    })
    expect(sockets).toHaveLength(1)

    await act(async () => {
      sockets[0].onopen?.()
      sockets[0].onclose?.()
      await Promise.resolve()
    })
    expect(sessions).toHaveBeenCalledOnce()

    await act(async () => {
      vi.advanceTimersByTime(reconnectDelay(0))
    })
    expect(sockets).toHaveLength(2)
  })
})
