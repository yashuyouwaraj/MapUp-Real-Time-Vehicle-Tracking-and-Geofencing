import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { CssBaseline, ThemeProvider as MuiThemeProvider, createTheme } from '@mui/material'

type ThemeMode = 'light' | 'dark'
interface ThemeContextValue {
  mode: ThemeMode
  toggleMode: () => void
}

const ThemeModeContext = createContext<ThemeContextValue | null>(null)

const colors = {
  light: {
    background: '#F2F0E9',
    paper: '#FFFFFF',
    sidebar: '#222522',
    primary: '#777F62',
    secondary: '#B76E4C',
    text: '#222522',
    muted: '#74766E',
    border: '#E4E0D6',
  },
  dark: {
    background: '#1B1E1A',
    paper: '#222522',
    sidebar: '#171A17',
    primary: '#929B79',
    secondary: '#C58460',
    text: '#F2F0E9',
    muted: '#AAA99F',
    border: '#3A3E37',
  },
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setMode] = useState<ThemeMode>(() => {
    try {
      return localStorage.getItem('mapup-theme') === 'dark' ? 'dark' : 'light'
    } catch {
      return 'light'
    }
  })
  const toggleMode = useCallback(() => {
    setMode((current) => {
      const next = current === 'light' ? 'dark' : 'light'
      try {
        localStorage.setItem('mapup-theme', next)
      } catch {
        // The current selection still applies when storage is unavailable.
      }
      document.documentElement.dataset.theme = next
      return next
    })
  }, [])

  const theme = useMemo(() => {
    const palette = colors[mode]
    return createTheme({
      palette: {
        mode,
        primary: { main: palette.primary, contrastText: mode === 'dark' ? '#171A17' : '#FFFFFF' },
        secondary: { main: palette.secondary },
        background: { default: palette.background, paper: palette.paper },
        text: { primary: palette.text, secondary: palette.muted },
        divider: palette.border,
        error: { main: '#A3443F' },
        warning: { main: palette.secondary },
        success: { main: palette.primary },
      },
      typography: {
        fontFamily: '"Inter", "IBM Plex Sans", "Segoe UI", sans-serif',
        h1: { fontSize: '1.85rem', fontWeight: 650, letterSpacing: '-0.035em' },
        h2: { fontSize: '1.35rem', fontWeight: 620, letterSpacing: '-0.025em' },
        h3: { fontSize: '1.05rem', fontWeight: 620 },
        button: { textTransform: 'none', fontWeight: 600 },
      },
      shape: { borderRadius: 10 },
      components: {
        MuiPaper: { styleOverrides: { root: { backgroundImage: 'none' } } },
        MuiCard: {
          styleOverrides: {
            root: {
              border: `1px solid ${palette.border}`,
              boxShadow: mode === 'light' ? '0 2px 10px rgba(34,37,34,.035)' : 'none',
            },
          },
        },
        MuiButton: { styleOverrides: { root: { borderRadius: 8, minHeight: 40 } } },
        MuiTextField: { defaultProps: { size: 'small' } },
        MuiTableCell: { styleOverrides: { root: { borderColor: palette.border } } },
      },
    })
  }, [mode])

  return (
    <ThemeModeContext.Provider value={{ mode, toggleMode }}>
      <MuiThemeProvider theme={theme}>
        <CssBaseline />
        {children}
      </MuiThemeProvider>
    </ThemeModeContext.Provider>
  )
}

export function useThemeMode() {
  const context = useContext(ThemeModeContext)
  if (!context) throw new Error('useThemeMode must be used within ThemeProvider')
  return context
}
