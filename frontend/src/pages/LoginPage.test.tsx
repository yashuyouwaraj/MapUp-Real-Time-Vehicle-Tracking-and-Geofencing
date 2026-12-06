// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LoginPage } from './LoginPage'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('login page', () => {
  it('shows a register button and invokes navigation when selected', () => {
    const onRegister = vi.fn()
    render(
      <LoginPage
        unavailable={false}
        onLogin={vi.fn().mockResolvedValue(undefined)}
        onRetry={vi.fn().mockResolvedValue(undefined)}
        onRegister={onRegister}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Register' }))

    expect(onRegister).toHaveBeenCalledOnce()
  })
})
