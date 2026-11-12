const notificationReadStateKey = 'mapup.notification-read-state.v1'

export function loadNotificationReadIDs() {
  const stored = sessionStorage.getItem(notificationReadStateKey)
  if (stored === null) return new Set<string>()

  try {
    const parsed: unknown = JSON.parse(stored)
    if (Array.isArray(parsed)) {
      return new Set(parsed.filter((value): value is string => typeof value === 'string'))
    }
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error
  }

  sessionStorage.removeItem(notificationReadStateKey)
  return new Set<string>()
}

export function saveNotificationReadIDs(eventIDs: ReadonlySet<string>) {
  sessionStorage.setItem(notificationReadStateKey, JSON.stringify([...eventIDs]))
}

export function clearNotificationReadState() {
  sessionStorage.removeItem(notificationReadStateKey)
}
