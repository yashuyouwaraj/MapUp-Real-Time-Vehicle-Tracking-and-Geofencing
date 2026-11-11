// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { ThemeProvider, useThemeMode } from './ThemeContext'

function ThemeToggleProbe() {
  const { mode, toggleMode } = useThemeMode()
  return <button onClick={toggleMode}>{mode}</button>
}

describe('ThemeProvider', () => {
  beforeEach(() => {
    cleanup()
    localStorage.clear()
    document.documentElement.dataset.theme = 'light'
  })

  it('toggles and persists the selected theme', () => {
    render(<ThemeProvider><ThemeToggleProbe /></ThemeProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'light' }))
    expect(screen.getByRole('button', { name: 'dark' })).toBeTruthy()
    expect(localStorage.getItem('mapup-theme')).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('loads the persisted dark theme', () => {
    localStorage.setItem('mapup-theme', 'dark')
    render(<ThemeProvider><ThemeToggleProbe /></ThemeProvider>)
    expect(screen.getByRole('button', { name: 'dark' })).toBeTruthy()
  })
})
