import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, getErrorMessage } from '../api/client'
import type { AlertHistoryEvent, LiveAlert } from '../types/api'
import {
  loadNotificationReadIDs,
  saveNotificationReadIDs,
} from '../utils/notificationReadState'

export type ApiStatus = 'checking' | 'online' | 'offline'

interface AppDataContextValue {
  apiStatus: ApiStatus
  setApiStatus: (status: ApiStatus) => void
  alerts: LiveAlert[]
  addAlert: (alert: LiveAlert) => void
  notifications: LiveAlert[]
  readNotificationIDs: ReadonlySet<string>
  unreadNotificationCount: number
  notificationsLoading: boolean
  notificationError: string
  markNotificationRead: (eventID: string) => void
  markAllNotificationsRead: () => void
}

const AppDataContext = createContext<AppDataContextValue | null>(null)

export function AppDataProvider({ children }: { children: ReactNode }) {
  const [apiStatus, setApiStatus] = useState<ApiStatus>('checking')
  const [alerts, setAlerts] = useState<LiveAlert[]>([])
  const [notifications, setNotifications] = useState<LiveAlert[]>([])
  const [readNotificationIDs, setReadNotificationIDs] = useState(loadNotificationReadIDs)
  const [notificationsLoading, setNotificationsLoading] = useState(true)
  const [notificationError, setNotificationError] = useState('')
  const seenEventIDs = useRef(new Set<string>())
  const unreadNotificationCount = notifications.reduce(
    (count, notification) => count + (readNotificationIDs.has(notification.event_id) ? 0 : 1),
    0,
  )

  useEffect(() => {
    let active = true
    const loadNotifications = async () => {
      try {
        const response = await api.alertHistory({ page: 1, limit: 100 })
        if (!active) return
        const history = response.alerts ?? []
        history.forEach(({ event_id }) => seenEventIDs.current.add(event_id))
        setNotifications((current) => mergeNotifications(current, history))
        setNotificationError('')
      } catch (reason) {
        if (active) setNotificationError(getErrorMessage(reason))
      } finally {
        if (active) setNotificationsLoading(false)
      }
    }
    void loadNotifications()
    return () => { active = false }
  }, [])

  useEffect(() => {
    saveNotificationReadIDs(readNotificationIDs)
  }, [readNotificationIDs])

  useEffect(() => {
    const clearSessionNotifications = () => {
      seenEventIDs.current.clear()
      setAlerts([])
      setNotifications([])
      setReadNotificationIDs(new Set())
      setNotificationError('')
      setNotificationsLoading(false)
    }
    window.addEventListener('mapup:session-ended', clearSessionNotifications)
    return () => window.removeEventListener('mapup:session-ended', clearSessionNotifications)
  }, [])

  const addAlert = useCallback((alert: LiveAlert) => {
    if (seenEventIDs.current.has(alert.event_id)) return
    seenEventIDs.current.add(alert.event_id)
    setAlerts((current) => [alert, ...current].slice(0, 100))
    setNotifications((current) => mergeNotifications(current, [alert]))
  }, [])

  const markNotificationRead = useCallback((eventID: string) => {
    setReadNotificationIDs((current) => {
      if (current.has(eventID)) return current
      return new Set([...current, eventID])
    })
  }, [])
  const markAllNotificationsRead = useCallback(() => {
    setReadNotificationIDs((current) => {
      const unreadIDs = notifications
        .map(({ event_id }) => event_id)
        .filter((eventID) => !current.has(eventID))
      if (unreadIDs.length === 0) return current
      return new Set([...current, ...unreadIDs])
    })
  }, [notifications])

  const value = useMemo(() => ({
    apiStatus,
    setApiStatus,
    alerts,
    addAlert,
    notifications,
    readNotificationIDs,
    unreadNotificationCount,
    notificationsLoading,
    notificationError,
    markNotificationRead,
    markAllNotificationsRead,
  }), [
    apiStatus,
    alerts,
    addAlert,
    notifications,
    readNotificationIDs,
    unreadNotificationCount,
    notificationsLoading,
    notificationError,
    markNotificationRead,
    markAllNotificationsRead,
  ])
  return <AppDataContext.Provider value={value}>{children}</AppDataContext.Provider>
}

export function useAppData() {
  const context = useContext(AppDataContext)
  if (!context) throw new Error('useAppData must be used within AppDataProvider')
  return context
}

function mergeNotifications(current: LiveAlert[], incoming: AlertHistoryEvent[] | LiveAlert[]) {
  const byID = new Map(current.map((event) => [event.event_id, event]))
  for (const event of incoming) {
    if (!byID.has(event.event_id)) byID.set(event.event_id, event)
  }
  return [...byID.values()].sort((first, second) =>
    Date.parse(second.timestamp) - Date.parse(first.timestamp),
  )
}
