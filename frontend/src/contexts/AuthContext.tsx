import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api } from '../api/client'
import type { RegisterAccountRequest } from '../types/api'

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated' | 'unavailable'

interface AuthContextValue {
  status: AuthStatus
  checkSession: () => Promise<void>
  login: (username: string, password: string) => Promise<void>
  register: (input: RegisterAccountRequest) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('loading')

  const checkSession = useCallback(async () => {
    setStatus('loading')
    try {
      const session = await api.session()
      if (session.authenticated) {
        setStatus('authenticated')
      } else {
        clearNotificationSession()
        setStatus('unauthenticated')
      }
    } catch {
      setStatus('unavailable')
    }
  }, [])

  const login = useCallback(async (username: string, password: string) => {
    await api.login(username, password)
    clearNotificationSession()
    setStatus('authenticated')
  }, [])

  const register = useCallback(async (input: RegisterAccountRequest) => {
    await api.register(input)
  }, [])

  const logout = useCallback(async () => {
    await api.logout()
    clearNotificationSession()
    setStatus('unauthenticated')
  }, [])

  useEffect(() => {
    const handleUnauthorized = () => {
      clearNotificationSession()
      setStatus('unauthenticated')
    }
    window.addEventListener('mapup:unauthorized', handleUnauthorized)
    void checkSession()
    return () => window.removeEventListener('mapup:unauthorized', handleUnauthorized)
  }, [checkSession])

  const value = useMemo(
    () => ({ status, checkSession, login, register, logout }),
    [status, checkSession, login, register, logout],
  )
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const context = useContext(AuthContext)
  if (!context) throw new Error('useAuth must be used within AuthProvider')
  return context
}

function clearNotificationSession() {
  window.dispatchEvent(new Event('mapup:session-ended'))
}
