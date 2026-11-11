import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from 'react'
import type { LiveAlert } from '../types/api'

export type ApiStatus = 'checking' | 'online' | 'offline'

interface AppDataContextValue {
  apiStatus: ApiStatus
  setApiStatus: (status: ApiStatus) => void
  alerts: LiveAlert[]
  addAlert: (alert: LiveAlert) => void
}

const AppDataContext = createContext<AppDataContextValue | null>(null)
const maximumRememberedEventIDs = 500

export function AppDataProvider({ children }: { children: ReactNode }) {
  const [apiStatus, setApiStatus] = useState<ApiStatus>('checking')
  const [alerts, setAlerts] = useState<LiveAlert[]>([])
  const seenEventIDs = useRef(new Set<string>())
  const eventIDOrder = useRef<string[]>([])
  const addAlert = useCallback((alert: LiveAlert) => {
    if (seenEventIDs.current.has(alert.event_id)) return
    seenEventIDs.current.add(alert.event_id)
    eventIDOrder.current.push(alert.event_id)
    if (eventIDOrder.current.length > maximumRememberedEventIDs) {
      const expiredEventID = eventIDOrder.current.shift()
      if (expiredEventID !== undefined) seenEventIDs.current.delete(expiredEventID)
    }
    setAlerts((current) => {
      return [alert, ...current].slice(0, 100)
    })
  }, [])

  const value = useMemo(() => ({ apiStatus, setApiStatus, alerts, addAlert }), [apiStatus, alerts, addAlert])
  return <AppDataContext.Provider value={value}>{children}</AppDataContext.Provider>
}

export function useAppData() {
  const context = useContext(AppDataContext)
  if (!context) throw new Error('useAppData must be used within AppDataProvider')
  return context
}
