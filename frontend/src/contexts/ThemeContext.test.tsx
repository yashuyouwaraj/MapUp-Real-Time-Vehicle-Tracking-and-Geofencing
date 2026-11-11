// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { ThemeProvider, themeTokens, useThemeMode } from './ThemeContext'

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

  it('uses the required brand palette and readable theme contrast', () => {
    expect(themeTokens.light.primary).toBe('#7C0E44')
    expect(themeTokens.light.brand).toBe('#7C0E44')
    expect(themeTokens.dark.brand).toBe('#7C0E44')
    expect(themeTokens.light.secondary).toBe('#AA5E7A')
    expect(themeTokens.light.highlight).toBe('#D49A9A')
    expect(themeTokens.light.soft).toBe('#F2DACE')
    expect(contrastRatio(themeTokens.light.text, themeTokens.light.background)).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(themeTokens.light.muted, themeTokens.light.background)).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(themeTokens.light.primary, '#FFFFFF')).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(themeTokens.light.secondary, '#FFFFFF')).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(themeTokens.dark.text, themeTokens.dark.background)).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(themeTokens.dark.muted, themeTokens.dark.background)).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(themeTokens.dark.primary, '#211B1F')).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(themeTokens.dark.secondary, '#211B1F')).toBeGreaterThanOrEqual(4.5)
  })
})

function contrastRatio(foreground: string, background: string) {
  const luminance = (hex: string) => {
    const channels = hex.match(/[A-Fa-f0-9]{2}/g)?.map((channel) => parseInt(channel, 16) / 255) ?? []
    const [red, green, blue] = channels.map((channel) =>
      channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4,
    )
    return 0.2126 * red + 0.7152 * green + 0.0722 * blue
  }
  const first = luminance(foreground)
  const second = luminance(background)
  return (Math.max(first, second) + 0.05) / (Math.min(first, second) + 0.05)
}
