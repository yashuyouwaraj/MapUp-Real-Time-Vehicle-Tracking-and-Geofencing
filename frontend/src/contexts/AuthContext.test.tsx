// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AuthProvider, useAuth } from './AuthContext'

function AuthProbe() {
  const { status, login } = useAuth()
  return (
    <>
      <output aria-label="Authentication status">{status}</output>
      <button onClick={() => void login('operator', 'test-password')}>Log in</button>
    </>
  )
}

describe('AuthProvider', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('restores a valid server session on startup', async () => {
    vi.spyOn(api, 'session').mockResolvedValue({ authenticated: true, time_ns: '1' })
    render(<AuthProvider><AuthProbe /></AuthProvider>)

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('authenticated')
    })
  })

  it('moves from unauthenticated to authenticated after login succeeds', async () => {
    vi.spyOn(api, 'session').mockResolvedValue({ authenticated: false, time_ns: '1' })
    const login = vi.spyOn(api, 'login').mockResolvedValue({ status: 'authenticated', time_ns: '1' })
    render(<AuthProvider><AuthProbe /></AuthProvider>)

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('unauthenticated')
    })
    fireEvent.click(screen.getByRole('button', { name: 'Log in' }))

    await waitFor(() => {
      expect(screen.getByLabelText('Authentication status').textContent).toBe('authenticated')
    })
    expect(login).toHaveBeenCalledWith('operator', 'test-password')
  })
})
