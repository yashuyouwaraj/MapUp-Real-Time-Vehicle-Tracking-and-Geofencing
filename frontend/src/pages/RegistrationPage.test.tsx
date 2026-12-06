// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { RegistrationPage } from './RegistrationPage'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('registration page', () => {
  it('submits normalized credentials and offers sign-in after registration', async () => {
    const onRegister = vi.fn().mockResolvedValue(undefined)
    const onLogin = vi.fn()
    render(<RegistrationPage onRegister={onRegister} onLogin={onLogin} />)

    fireEvent.change(screen.getByLabelText(/Username/), { target: { value: 'Fleet_One' } })
    fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'PERSON@EXAMPLE.COM' } })
    fireEvent.change(screen.getByLabelText(/^Password/), { target: { value: 'correct horse battery' } })
    fireEvent.change(screen.getByLabelText(/Confirm password/), { target: { value: 'correct horse battery' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create account' }))

    await waitFor(() => expect(onRegister).toHaveBeenCalledWith({
      username: 'fleet_one',
      email: 'person@example.com',
      password: 'correct horse battery',
      confirm_password: 'correct horse battery',
    }))
    expect(await screen.findByText('Account created. You can now sign in.')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Back to sign in' }))
    expect(onLogin).toHaveBeenCalledOnce()
  })

  it('rejects mismatched confirmation before calling the API', async () => {
    const onRegister = vi.fn()
    render(<RegistrationPage onRegister={onRegister} onLogin={vi.fn()} />)
    fireEvent.change(screen.getByLabelText(/Username/), { target: { value: 'fleet_one' } })
    fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'one@example.com' } })
    fireEvent.change(screen.getByLabelText(/^Password/), { target: { value: 'correct horse battery' } })
    fireEvent.change(screen.getByLabelText(/Confirm password/), { target: { value: 'different password' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create account' }))

    expect(await screen.findByText('Passwords do not match.')).toBeTruthy()
    expect(onRegister).not.toHaveBeenCalled()
  })

  it('shows safe server errors', async () => {
    const onRegister = vi.fn().mockRejectedValue(new Error('account could not be created'))
    render(<RegistrationPage onRegister={onRegister} onLogin={vi.fn()} />)
    fireEvent.change(screen.getByLabelText(/Username/), { target: { value: 'fleet_one' } })
    fireEvent.change(screen.getByLabelText(/Email/), { target: { value: 'one@example.com' } })
    fireEvent.change(screen.getByLabelText(/^Password/), { target: { value: 'correct horse battery' } })
    fireEvent.change(screen.getByLabelText(/Confirm password/), { target: { value: 'correct horse battery' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create account' }))

    expect(await screen.findByText('account could not be created')).toBeTruthy()
  })
})
