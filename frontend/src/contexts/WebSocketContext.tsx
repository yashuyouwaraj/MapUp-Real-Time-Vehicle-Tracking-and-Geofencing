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

    const scheduleReconnect = async () => {
      try {
        const { authenticated } = await api.session()
        if (!active) return
        if (!authenticated) {
          setStatus('disconnected')
          window.dispatchEvent(new Event('mapup:unauthorized'))
          return
        }
      } catch {
        if (!active) return
      }

      if (!active) return
      reconnectTimer = window.setTimeout(connect, reconnectDelay(attempt))
      attempt += 1
    }

    const connect = async () => {
      if (!active) return
      setStatus(attempt === 0 ? 'connecting' : 'reconnecting')
      try {
        const keyPair = await crypto.subtle.generateKey(
          { name: 'ECDSA', namedCurve: 'P-256' },
          false,
          ['sign', 'verify'],
        )
        const publicKeyBytes = new Uint8Array(await crypto.subtle.exportKey('raw', keyPair.publicKey))
        const publicKey = encodeBase64Url(publicKeyBytes)
        const { ticket, challenge } = await api.websocketTicket(publicKey)
        if (!active) return
        const challengeBytes = decodeBase64Url(challenge)
        const signature = new Uint8Array(await crypto.subtle.sign(
          { name: 'ECDSA', hash: 'SHA-256' },
          keyPair.privateKey,
          challengeBytes,
        ))
        const currentSocket = new WebSocket(websocketURL(), [
          'mapup-alerts-v1',
          `mapup-ticket.${ticket}`,
          `mapup-challenge.${challenge}`,
          `mapup-proof.${encodeBase64Url(signature)}`,
        ])
        socket = currentSocket
        currentSocket.onopen = () => {
          attempt = 0
          setStatus('connected')
        }
        currentSocket.onmessage = (event) => {
          try {
            const alert = JSON.parse(String(event.data)) as LiveAlert
            if (isLiveAlert(alert)) addAlert(alert)
          } catch {
            // Ignore malformed server messages; they cannot be rendered as alerts.
          }
        }
        currentSocket.onerror = () => currentSocket.close()
        currentSocket.onclose = () => {
          if (!active) return
          setStatus('reconnecting')
          void scheduleReconnect()
        }
      } catch {
        if (!active) return
        setStatus('reconnecting')
        void scheduleReconnect()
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

function encodeBase64Url(bytes: Uint8Array): string {
  let binary = ''
  for (const byte of bytes) binary += String.fromCharCode(byte)
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

function decodeBase64Url(value: string): Uint8Array<ArrayBuffer> {
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/')
  const padded = base64.padEnd(Math.ceil(base64.length / 4) * 4, '=')
  const decoded = atob(padded)
  const bytes = new Uint8Array(decoded.length)
  for (let index = 0; index < decoded.length; index += 1) {
    bytes[index] = decoded.charCodeAt(index)
  }
  return bytes
}
