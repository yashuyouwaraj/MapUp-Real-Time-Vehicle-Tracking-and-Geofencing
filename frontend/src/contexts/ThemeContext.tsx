import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { CssBaseline, ThemeProvider as MuiThemeProvider, createTheme } from '@mui/material'

type ThemeMode = 'light' | 'dark'
interface ThemeContextValue {
  mode: ThemeMode
  toggleMode: () => void
}

const ThemeModeContext = createContext<ThemeContextValue | null>(null)

export const themeTokens = {
  light: {
    brand: '#7C0E44',
    background: '#F7F5F2',
    paper: '#FFFFFF',
    raised: '#FBF9F7',
    sidebar: '#292326',
    primary: '#7C0E44',
    secondary: '#AA5E7A',
    highlight: '#D49A9A',
    soft: '#F2DACE',
    text: '#282326',
    muted: '#696267',
    border: '#E7E1E3',
    success: '#386B55',
    error: '#A13D45',
    info: '#526B78',
  },
  dark: {
    brand: '#7C0E44',
    background: '#211B1F',
    paper: '#2B2429',
    raised: '#342B31',
    sidebar: '#1D181B',
    primary: '#D49A9A',
    secondary: '#D18AA1',
    highlight: '#E4B7B6',
    soft: '#4B303C',
    text: '#F6F0F1',
    muted: '#C4B8BD',
    border: '#4A3C43',
    success: '#8FC5A6',
    error: '#E39AA0',
    info: '#9AB9C8',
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
    const palette = themeTokens[mode]
    return createTheme({
      palette: {
        mode,
        primary: { main: palette.primary, contrastText: mode === 'dark' ? '#171A17' : '#FFFFFF' },
        secondary: { main: palette.secondary, contrastText: mode === 'dark' ? '#211B1F' : '#FFFFFF' },
        background: { default: palette.background, paper: palette.paper },
        text: { primary: palette.text, secondary: palette.muted },
        divider: palette.border,
        error: { main: palette.error },
        warning: { main: mode === 'dark' ? '#E1B071' : '#8A5A24' },
        success: { main: palette.success },
        info: { main: palette.info },
      },
      typography: {
        fontFamily: '"Inter", "IBM Plex Sans", "Segoe UI", sans-serif',
        h1: { fontSize: '1.8rem', fontWeight: 680, letterSpacing: '-0.04em', lineHeight: 1.15 },
        h2: { fontSize: '1.15rem', fontWeight: 650, letterSpacing: '-0.02em', lineHeight: 1.3 },
        h3: { fontSize: '0.95rem', fontWeight: 650, letterSpacing: '-0.01em' },
        body1: { fontSize: '0.875rem', lineHeight: 1.5 },
        body2: { fontSize: '0.8125rem', lineHeight: 1.45 },
        caption: { fontSize: '0.7rem', lineHeight: 1.45 },
        button: { textTransform: 'none', fontWeight: 620, fontSize: '0.8125rem' },
      },
      shape: { borderRadius: 8 },
      components: {
        MuiPaper: { styleOverrides: { root: { backgroundImage: 'none' } } },
        MuiCard: {
          styleOverrides: {
            root: {
              border: `1px solid ${palette.border}`,
              borderRadius: 8,
              boxShadow: mode === 'light' ? '0 1px 2px rgba(39,25,32,.035)' : 'none',
            },
          },
        },
        MuiButton: {
          styleOverrides: {
            root: { borderRadius: 6, minHeight: 36, paddingInline: 13, boxShadow: 'none' },
            contained: { '&:hover': { boxShadow: 'none' } },
          },
        },
        MuiIconButton: { styleOverrides: { root: { borderRadius: 7 } } },
        MuiTextField: { defaultProps: { size: 'small', variant: 'outlined' } },
        MuiOutlinedInput: {
          styleOverrides: {
            root: { borderRadius: 6 },
            notchedOutline: { borderColor: palette.border },
          },
        },
        MuiTableCell: {
          styleOverrides: {
            root: { borderColor: palette.border, padding: '10px 12px' },
            head: { backgroundColor: mode === 'dark' ? palette.raised : '#F8F6F5' },
          },
        },
        MuiTableRow: { styleOverrides: { root: { '&:last-child td': { borderBottom: 0 } } } },
        MuiChip: { styleOverrides: { root: { borderRadius: 5, fontWeight: 600 } } },
        MuiDialog: { styleOverrides: { paper: { border: `1px solid ${palette.border}`, borderRadius: 10 } } },
        MuiTooltip: { styleOverrides: { tooltip: { borderRadius: 5, fontSize: '0.72rem' } } },
        MuiAlert: { styleOverrides: { root: { borderRadius: 6 } } },
        MuiCssBaseline: {
          styleOverrides: {
            body: {
              backgroundColor: palette.background,
              '& ::selection': { backgroundColor: palette.soft, color: palette.text },
              '& :focus-visible': { outline: `2px solid ${palette.secondary}`, outlineOffset: 2 },
            },
          },
        },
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
