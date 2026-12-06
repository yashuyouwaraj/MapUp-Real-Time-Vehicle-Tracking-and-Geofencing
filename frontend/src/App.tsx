import { Suspense, lazy, useEffect, useMemo, useState } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import {
  Alert,
  Box,
  CircularProgress,
  Snackbar,
  Typography,
} from '@mui/material'
import {
  AccountTreeOutlined,
  DashboardOutlined,
  DirectionsCarOutlined,
  GpsFixedOutlined,
  NotificationsOutlined,
  TimelineOutlined,
} from '@mui/icons-material'
import { ThemeProvider, useThemeMode } from './contexts/ThemeContext'
import { AppDataProvider, useAppData } from './contexts/AppDataContext'
import { WebSocketProvider, useWebSocket } from './contexts/WebSocketContext'
import { AuthProvider, useAuth } from './contexts/AuthContext'
import { AppShell } from './layouts/AppShell'
import { LoginPage } from './pages/LoginPage'
import { RegistrationPage } from './pages/RegistrationPage'
import { api } from './api/client'

const OverviewPage = lazy(() => import('./pages/OverviewPage'))
const TrackingPage = lazy(() => import('./pages/TrackingPage'))
const GeofencesPage = lazy(() => import('./pages/GeofencesPage'))
const VehiclesPage = lazy(() => import('./pages/VehiclesPage'))
const AlertsPage = lazy(() => import('./pages/AlertsPage'))
const ViolationsPage = lazy(() => import('./pages/ViolationsPage'))

export default function App() {
  return (
    <ThemeProvider>
      <BrowserRouter>
        <AuthProvider>
          <AuthenticationGate />
        </AuthProvider>
      </BrowserRouter>
    </ThemeProvider>
  )
}

function AuthenticationGate() {
  const auth = useAuth()
  const location = useLocation()
  const navigate = useNavigate()
  if (auth.status === 'loading') return <PageLoading />
  if (auth.status !== 'authenticated') {
    if (location.pathname === '/register') {
      return (
        <RegistrationPage
          onRegister={auth.register}
          onLogin={() => navigate('/login')}
        />
      )
    }
    return (
      <LoginPage
        unavailable={auth.status === 'unavailable'}
        onLogin={auth.login}
        onRetry={auth.checkSession}
        onRegister={() => navigate('/register')}
      />
    )
  }
  return (
    <AppDataProvider>
      <WebSocketProvider>
        <Application />
      </WebSocketProvider>
    </AppDataProvider>
  )
}

const navigation = [
  { label: 'Overview', path: '/', icon: <DashboardOutlined /> },
  { label: 'Live Tracking', path: '/tracking', icon: <GpsFixedOutlined /> },
  { label: 'Geofences', path: '/geofences', icon: <AccountTreeOutlined /> },
  { label: 'Vehicles', path: '/vehicles', icon: <DirectionsCarOutlined /> },
  { label: 'Alerts', path: '/alerts', icon: <NotificationsOutlined /> },
  { label: 'Violations History', path: '/violations', icon: <TimelineOutlined /> },
]

function Application() {
  const [drawerOpen, setDrawerOpen] = useState(false)
  const location = useLocation()
  const { mode, toggleMode } = useThemeMode()
  const { alerts, apiStatus, setApiStatus } = useAppData()
  const { status } = useWebSocket()
  const { logout } = useAuth()
  const [snackbarAlert, setSnackbarAlert] = useState<string | null>(null)

  useEffect(() => {
    let active = true
    let timer: number | undefined
    let failures = 0
    const check = async () => {
      try {
        const readiness = await api.readiness()
        if (readiness.status !== 'ok') throw new Error('API is not ready.')
        if (active) {
          failures = 0
          setApiStatus('online')
        }
      } catch {
        if (active) {
          failures += 1
          setApiStatus('offline')
        }
      }
      if (active) {
        const delay = failures === 0 ? 15_000 : Math.min(1000 * 2 ** (failures - 1), 30_000)
        timer = window.setTimeout(() => void check(), delay)
      }
    }
    void check()
    return () => {
      active = false
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [setApiStatus])
  const page = useMemo(
    () => navigation.find((item) => item.path === location.pathname) ?? navigation[0],
    [location.pathname],
  )

  return (
    <AppShell
      title={page.label}
      navigation={navigation}
      drawerOpen={drawerOpen}
      onDrawerClose={() => setDrawerOpen(false)}
      onMenuClick={() => setDrawerOpen(true)}
      themeMode={mode}
      onThemeToggle={toggleMode}
      websocketStatus={status}
      apiStatus={apiStatus}
      onLogout={() => void logout()}
    >
      <Suspense fallback={<PageLoading />}>
        <Routes>
          <Route path="/" element={<OverviewPage />} />
          <Route path="/tracking" element={<TrackingPage />} />
          <Route path="/geofences" element={<GeofencesPage />} />
          <Route path="/vehicles" element={<VehiclesPage />} />
          <Route path="/alerts" element={<AlertsPage />} />
          <Route path="/violations" element={<ViolationsPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Suspense>
      <Snackbar
        open={snackbarAlert !== null}
        autoHideDuration={7000}
        onClose={() => setSnackbarAlert(null)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
      >
        <Alert severity="warning" variant="filled" onClose={() => setSnackbarAlert(null)}>
          {snackbarAlert}
        </Alert>
      </Snackbar>
      <AlertListener onAlert={setSnackbarAlert} alerts={alerts} />
    </AppShell>
  )
}

function AlertListener({
  alerts,
  onAlert,
}: {
  alerts: ReturnType<typeof useAppData>['alerts']
  onAlert: (message: string | null) => void
}) {
  const latest = alerts[0]
  useEffect(() => {
    if (latest) onAlert(`${latest.event_type.toUpperCase()} · ${latest.vehicle.vehicle_number} · ${latest.geofence.geofence_name}`)
  }, [latest, onAlert])
  return null
}

function PageLoading() {
  return (
    <Box className="page-loading">
      <CircularProgress size={24} />
      <Typography color="text.secondary">Loading operations workspace…</Typography>
    </Box>
  )
}
