// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AuthProvider, useAuth } from './AuthContext'
import {
  loadNotificationReadIDs,
  saveNotificationReadIDs,
} from '../utils/notificationReadState'

function AuthProbe() {
  const { status, login, register, logout } = useAuth()
  return (
    <>
      <output aria-label="Authentication status">{status}</output>
      <button onClick={() => void login('operator', 'test-password')}>Log in</button>
      <button onClick={() => void register({
        username: 'fleet_one',
        email: 'one@example.com',
        password: 'correct horse battery',
        confirm_password: 'correct horse battery',
      })}>Register</button>
      <button onClick={() => void logout()}>Log out</button>
    </>
  )
}

describe('AuthProvider', () => {
  afterEach(() => {
    cleanup()
    sessionStorage.clear()
    vi.restoreAllMocks()
  })

  it('restores a valid server session on startup', async () => {
    vi.spyOn(api, 'session').mockResolvedValue({ authenticated: true, time_ns: '1' })
    render(<AuthProvider><AuthProbe /></AuthProvider>)

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('authenticated')
    })
  })

  it('preserves notification read state when logging in again', async () => {
    saveNotificationReadIDs(new Set(['old-event']))
    vi.spyOn(api, 'session').mockResolvedValue({ authenticated: false, time_ns: '1' })
    const login = vi.spyOn(api, 'login').mockResolvedValue({ status: 'authenticated', time_ns: '1' })
    render(<AuthProvider><AuthProbe /></AuthProvider>)

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('unauthenticated')
    })
    expect(loadNotificationReadIDs().has('old-event')).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: 'Log in' }))

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('authenticated')
    })
    expect(login).toHaveBeenCalledWith('operator', 'test-password')
  })

  it('preserves notification read state on logout for the next login', async () => {
    saveNotificationReadIDs(new Set(['event-1']))
    vi.spyOn(api, 'session').mockResolvedValue({ authenticated: true, time_ns: '1' })
    vi.spyOn(api, 'logout').mockResolvedValue({ status: 'logged_out', time_ns: '2' })
    render(<AuthProvider><AuthProbe /></AuthProvider>)

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('authenticated')
    })
    fireEvent.click(screen.getByRole('button', { name: 'Log out' }))

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('unauthenticated')
    })
    expect(loadNotificationReadIDs().has('event-1')).toBe(true)
  })

  it('registers without changing the existing unauthenticated session state', async () => {
    vi.spyOn(api, 'session').mockResolvedValue({ authenticated: false, time_ns: '1' })
    const register = vi.spyOn(api, 'register').mockResolvedValue({ status: 'registered', time_ns: '2' })
    render(<AuthProvider><AuthProbe /></AuthProvider>)

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('unauthenticated')
    })
    fireEvent.click(screen.getByRole('button', { name: 'Register' }))

    await waitFor(() => expect(register).toHaveBeenCalledWith({
      username: 'fleet_one',
      email: 'one@example.com',
      password: 'correct horse battery',
      confirm_password: 'correct horse battery',
    }))
    expect(screen.getByLabelText('Authentication status').textContent).toBe('unauthenticated')
  })
})
