import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api } from '../api/client'

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated' | 'unavailable'

interface AuthContextValue {
  status: AuthStatus
  checkSession: () => Promise<void>
  login: (username: string, password: string) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('loading')

  const checkSession = useCallback(async () => {
    setStatus('loading')
    try {
      const session = await api.session()
      setStatus(session.authenticated ? 'authenticated' : 'unauthenticated')
    } catch {
      setStatus('unavailable')
    }
  }, [])

  const login = useCallback(async (username: string, password: string) => {
    await api.login(username, password)
    setStatus('authenticated')
  }, [])

  const logout = useCallback(async () => {
    await api.logout()
    setStatus('unauthenticated')
  }, [])

  useEffect(() => {
    const handleUnauthorized = () => setStatus('unauthenticated')
    window.addEventListener('mapup:unauthorized', handleUnauthorized)
    void checkSession()
    return () => window.removeEventListener('mapup:unauthorized', handleUnauthorized)
  }, [checkSession])

  const value = useMemo(() => ({ status, checkSession, login, logout }), [status, checkSession, login, logout])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const context = useContext(AuthContext)
  if (!context) throw new Error('useAuth must be used within AuthProvider')
  return context
}
