import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useAppData } from './AppDataContext'
import type { LiveAlert } from '../types/api'
import { api, websocketURL } from '../api/client'

export type WebSocketStatus = 'connecting' | 'connected' | 'reconnecting' | 'disconnected'

interface WebSocketContextValue {
  status: WebSocketStatus
}

const WebSocketContext = createContext<WebSocketContextValue | null>(null)
const maximumBackoff = 30_000

export function reconnectDelay(attempt: number): number {
  return Math.min(1000 * 2 ** Math.max(0, attempt), maximumBackoff)
}

export function WebSocketProvider({ children }: { children: ReactNode }) {
  const { addAlert } = useAppData()
  const [status, setStatus] = useState<WebSocketStatus>('connecting')

  useEffect(() => {
    let active = true
    let attempt = 0
    let socket: WebSocket | null = null
    let reconnectTimer: number | undefined

    const connect = () => {
      if (!active) return
      setStatus(attempt === 0 ? 'connecting' : 'reconnecting')
      socket = new WebSocket(websocketURL())
      socket.onopen = () => {
        attempt = 0
        setStatus('connected')
      }
      socket.onmessage = (event) => {
        try {
          const alert = JSON.parse(String(event.data)) as LiveAlert
          if (isLiveAlert(alert)) addAlert(alert)
        } catch {
          // Ignore malformed server messages; they cannot be rendered as alerts.
        }
      }
      socket.onerror = () => socket?.close()
      socket.onclose = () => {
        if (!active) return
        setStatus('reconnecting')
        void api.session().then(({ authenticated }) => {
          if (!active) return
          if (!authenticated) {
            setStatus('disconnected')
            window.dispatchEvent(new Event('mapup:unauthorized'))
            return
          }
          reconnectTimer = window.setTimeout(connect, reconnectDelay(attempt))
          attempt += 1
        }).catch(() => {
          if (!active) return
          reconnectTimer = window.setTimeout(connect, reconnectDelay(attempt))
          attempt += 1
        })
      }
    }

    reconnectTimer = window.setTimeout(connect, 0)
    return () => {
      active = false
      if (reconnectTimer !== undefined) window.clearTimeout(reconnectTimer)
      socket?.close(1000, 'application unmounted')
      setStatus('disconnected')
    }
  }, [addAlert])

  const value = useMemo(() => ({ status }), [status])
  return <WebSocketContext.Provider value={value}>{children}</WebSocketContext.Provider>
}

export function useWebSocket() {
  const context = useContext(WebSocketContext)
  if (!context) throw new Error('useWebSocket must be used within WebSocketProvider')
  return context
}

function isLiveAlert(value: unknown): value is LiveAlert {
  if (!value || typeof value !== 'object') return false
  const candidate = value as Partial<LiveAlert>
  return typeof candidate.event_id === 'string' &&
    (candidate.event_type === 'entry' || candidate.event_type === 'exit') &&
    typeof candidate.timestamp === 'string' &&
    !!candidate.vehicle && typeof candidate.vehicle.vehicle_id === 'string' &&
    typeof candidate.vehicle.vehicle_number === 'string' &&
    typeof candidate.vehicle.driver_name === 'string' &&
    !!candidate.geofence && typeof candidate.geofence.geofence_id === 'string' &&
    typeof candidate.geofence.geofence_name === 'string' &&
    typeof candidate.geofence.category === 'string' &&
    !!candidate.location && typeof candidate.location.latitude === 'number' &&
    typeof candidate.location.longitude === 'number'
}
