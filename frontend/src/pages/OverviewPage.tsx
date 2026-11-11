import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Box,
  Card,
  CardContent,
  Chip,
  Divider,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material'
import DirectionsCarOutlined from '@mui/icons-material/DirectionsCarOutlined'
import GpsFixedOutlined from '@mui/icons-material/GpsFixedOutlined'
import NotificationsActiveOutlined from '@mui/icons-material/NotificationsActiveOutlined'
import ReportProblemOutlined from '@mui/icons-material/ReportProblemOutlined'
import { Link } from 'react-router-dom'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip as ChartTooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { api, getErrorMessage } from '../api/client'
import { useAppData } from '../contexts/AppDataContext'
import { EmptyState, ErrorState, LoadingState } from '../components/Feedback'
import { MetricCard } from '../components/MetricCard'
import { PageHeader } from '../components/PageHeader'
import { StatusLabel } from '../components/StatusLabel'
import { useApiRecovery } from '../hooks/useApiRecovery'
import { violationTrend } from '../utils/dashboard'
import type { Geofence, Vehicle, Violation } from '../types/api'

interface DashboardData {
  geofences: Geofence[]
  vehicles: Vehicle[]
  violations: Violation[]
}

const initialData: DashboardData = { geofences: [], vehicles: [], violations: [] }
const chartTooltipStyle = {
  backgroundColor: 'var(--map-surface)',
  border: '1px solid var(--map-border)',
  borderRadius: 6,
  color: 'var(--map-text)',
  fontSize: 12,
}
const chartTooltipLabelStyle = { color: 'var(--map-text)', fontWeight: 600 }

export default function OverviewPage() {
  const [data, setData] = useState(initialData)
  const [dataLoaded, setDataLoaded] = useState(false)
  const [stale, setStale] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const hasLoadedData = useRef(false)
  const { alerts } = useAppData()
  const load = useCallback(async () => {
    const results = await Promise.allSettled([
      api.geofences(),
      api.vehicles(),
      api.violations({ limit: 500 }),
    ])
    setError('')
    const messages = results
      .filter((result): result is PromiseRejectedResult => result.status === 'rejected')
      .map((result) => getErrorMessage(result.reason))
    if (results[0].status === 'fulfilled' && results[1].status === 'fulfilled' && results[2].status === 'fulfilled') {
      setData({
        geofences: results[0].value.geofences ?? [],
        vehicles: results[1].value.vehicles ?? [],
        violations: results[2].value.violations ?? [],
      })
      hasLoadedData.current = true
      setDataLoaded(true)
      setStale(false)
    } else {
      setError(messages.join(' '))
      setStale(hasLoadedData.current)
    }
    setLoading(false)
  }, [])

  useEffect(() => { void load() }, [load])
  const apiOffline = useApiRecovery(load)
  useEffect(() => {
    if (apiOffline && dataLoaded) setStale(true)
  }, [apiOffline, dataLoaded])
  const displayError = error || (stale && dataLoaded
    ? apiOffline ? 'API is offline.' : 'Refreshing with the last successful data.'
    : '')
  const dataIsStale = dataLoaded && (stale || Boolean(error) || apiOffline)

  const todayViolations = useMemo(
    () => data.violations.filter((item) => isToday(item.timestamp)),
    [data.violations],
  )
  const todayAlerts = useMemo(() => alerts.filter((item) => isToday(item.timestamp)), [alerts])
  const activity = useMemo(() => hourlyActivity(alerts), [alerts])
  const hasRecentActivity = activity.some((item) => item.events > 0)
  const eventSummary = useMemo(() => [
    { event: 'Entry', count: alerts.filter((item) => item.event_type === 'entry').length },
    { event: 'Exit', count: alerts.filter((item) => item.event_type === 'exit').length },
  ], [alerts])
  const trends = useMemo(() => violationTrend(data.violations), [data.violations])
  const activeVehicles = data.vehicles.filter((vehicle) => vehicle.status.toLowerCase() === 'active').length
  const statusSummary = useMemo(() => statusCounts(data.vehicles), [data.vehicles])

  if (loading) return <LoadingState label="Loading fleet overview" />
  return (
    <Box className="page-stack">
      <PageHeader
        eyebrow="OPERATIONS SNAPSHOT"
        title="Fleet overview"
        description="A live view of registered assets, geofences and recent activity."
        action={<Chip
          label={displayError ? dataLoaded ? 'Showing cached API data' : 'API data unavailable' : 'Data from API'}
          variant="outlined"
          size="small"
        />}
      />
      {displayError && <ErrorState message={displayError} stale={dataIsStale} onRetry={() => void load()} />}

      <Box className="metric-grid">
        <MetricCard label="Total vehicles" value={dataLoaded ? data.vehicles.length : '—'} icon={<DirectionsCarOutlined />} detail={dataLoaded ? `${activeVehicles} active in fleet` : 'API data unavailable'} />
        <MetricCard label="Active vehicles" value={dataLoaded ? activeVehicles : '—'} icon={<GpsFixedOutlined />} detail={dataLoaded ? 'Based on vehicle status' : 'API data unavailable'} />
        <MetricCard label="Total geofences" value={dataLoaded ? data.geofences.length : '—'} icon={<GpsFixedOutlined />} detail={dataLoaded ? 'Configured operational zones' : 'API data unavailable'} />
        <MetricCard label="Alerts today" value={todayAlerts.length} icon={<NotificationsActiveOutlined />} detail="Events received this session" />
        <MetricCard label="Violations today" value={dataLoaded ? todayViolations.length : '—'} icon={<ReportProblemOutlined />} detail={dataLoaded ? 'From latest 500 records' : 'API data unavailable'} />
      </Box>

      <Box className="dashboard-grid">
        <Card className={`chart-card${!hasRecentActivity ? ' chart-card-empty' : ''}`}>
          <CardContent>
            <Box className="card-heading">
              <Box>
                <Typography variant="h3">Vehicle activity</Typography>
                <Typography variant="caption" color="text.secondary">Live alerts by hour · latest 8 hours</Typography>
              </Box>
              <Chip size="small" label="SESSION DATA" variant="outlined" />
            </Box>
            <Box className={`chart-container${!hasRecentActivity ? ' compact-chart-container' : ''}`}>
              {!hasRecentActivity ? <EmptyState
                title={alerts.length === 0 ? 'No live activity yet' : 'No activity in the latest 8 hours'}
                description={alerts.length === 0
                  ? 'Entry and exit events appear here when the alert stream delivers them.'
                  : 'Earlier session events remain available in Recent alerts.'}
              /> : (
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={activity} margin={{ left: -18, right: 8, top: 10 }}>
                    <defs>
                      <linearGradient id="activity-fill" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor="var(--map-primary)" stopOpacity={0.2} />
                        <stop offset="100%" stopColor="var(--map-primary)" stopOpacity={0.01} />
                      </linearGradient>
                    </defs>
                    <CartesianGrid strokeDasharray="3 5" vertical={false} stroke="var(--map-border)" />
                    <XAxis dataKey="hour" axisLine={false} tickLine={false} tick={{ fill: 'var(--map-muted)', fontSize: 11 }} />
                    <YAxis allowDecimals={false} axisLine={false} tickLine={false} tick={{ fill: 'var(--map-muted)', fontSize: 11 }} />
                    <ChartTooltip contentStyle={chartTooltipStyle} labelStyle={chartTooltipLabelStyle} />
                    <Area type="monotone" dataKey="events" stroke="var(--map-primary)" strokeWidth={2} fill="url(#activity-fill)" />
                  </AreaChart>
                </ResponsiveContainer>
              )}
            </Box>
          </CardContent>
        </Card>
        <Card className={`chart-card${alerts.length === 0 ? ' chart-card-empty' : ''}`}>
          <CardContent>
            <Box className="card-heading">
              <Box>
                <Typography variant="h3">Entry vs exit</Typography>
                <Typography variant="caption" color="text.secondary">Received alert events · current session</Typography>
              </Box>
              <Chip size="small" label="SESSION DATA" variant="outlined" />
            </Box>
            <Box className={`chart-container${alerts.length === 0 ? ' compact-chart-container' : ''}`}>
              {alerts.length === 0 ? <EmptyState title="Waiting for events" description="No alert events have been received during this session." /> : (
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={eventSummary} margin={{ left: -18, right: 8, top: 12 }}>
                    <CartesianGrid strokeDasharray="3 5" vertical={false} stroke="var(--map-border)" />
                    <XAxis dataKey="event" axisLine={false} tickLine={false} tick={{ fill: 'var(--map-muted)', fontSize: 12 }} />
                    <YAxis allowDecimals={false} axisLine={false} tickLine={false} tick={{ fill: 'var(--map-muted)', fontSize: 11 }} />
                    <ChartTooltip contentStyle={chartTooltipStyle} labelStyle={chartTooltipLabelStyle} />
                    <Bar dataKey="count" fill="var(--map-secondary)" radius={[4, 4, 0, 0]} maxBarSize={48} />
                  </BarChart>
                </ResponsiveContainer>
              )}
            </Box>
          </CardContent>
        </Card>
        <Card className={`chart-card${!dataLoaded || data.violations.length === 0 ? ' chart-card-empty' : ''}`}>
          <CardContent>
            <Box className="card-heading">
              <Box>
                <Typography variant="h3">Violation trend</Typography>
                <Typography variant="caption" color="text.secondary">Latest history records · returned by API</Typography>
              </Box>
              <Chip size="small" label={dataLoaded ? `HISTORY · ${data.violations.length} records` : 'API unavailable'} variant="outlined" />
            </Box>
            <Box className={`chart-container short-chart${!dataLoaded || data.violations.length === 0 ? ' compact-chart-container' : ''}`}>
              {!dataLoaded ? <EmptyState title="Violation history unavailable" description="Connect to the backend to load persisted records." /> : data.violations.length === 0 ? <EmptyState title="No violations recorded" description="Persisted violation history will be summarized here." /> : (
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={trends} margin={{ left: -18, right: 8, top: 10 }}>
                    <CartesianGrid strokeDasharray="3 5" vertical={false} stroke="var(--map-border)" />
                    <XAxis dataKey="day" axisLine={false} tickLine={false} tick={{ fill: 'var(--map-muted)', fontSize: 11 }} />
                    <YAxis allowDecimals={false} axisLine={false} tickLine={false} tick={{ fill: 'var(--map-muted)', fontSize: 11 }} />
                    <ChartTooltip contentStyle={chartTooltipStyle} labelStyle={chartTooltipLabelStyle} />
                    <Bar dataKey="count" fill="var(--map-primary)" radius={[4, 4, 0, 0]} maxBarSize={40} minPointSize={4} />
                  </BarChart>
                </ResponsiveContainer>
              )}
            </Box>
          </CardContent>
        </Card>
        <Card className="status-card">
          <CardContent>
            <Box className="card-heading">
              <Box>
                <Typography variant="h3">Vehicle status</Typography>
                <Typography variant="caption" color="text.secondary">As reported by the vehicle registry</Typography>
              </Box>
            </Box>
            <Stack
              spacing={1.8}
              className={`status-list${!dataLoaded || statusSummary.length === 0 ? ' status-list-empty' : ''}`}
            >
              {!dataLoaded ? <EmptyState title="Vehicle status unavailable" description="Connect to the backend to load the fleet registry." /> : statusSummary.length === 0 ? <EmptyState title="No registered vehicles" description="Register vehicles to see their reported status." /> : statusSummary.map(({ status, count }) => (
                <Box key={status} className="status-row">
                  <StatusLabel status={status} />
                  <Typography className="tabular-number" sx={{ fontWeight: 600 }}>{count}</Typography>
                </Box>
              ))}
            </Stack>
            <Divider className="status-divider" />
            <Link to="/vehicles" className="text-link">View vehicle registry →</Link>
          </CardContent>
        </Card>
      </Box>

      <Box className="recent-grid">
        <Card className={alerts.length === 0 ? 'recent-card-empty' : undefined}>
          <CardContent>
            <Box className="card-heading">
              <Box>
                <Typography variant="h3">Recent alerts</Typography>
                <Typography variant="caption" color="text.secondary">Live events from this session only</Typography>
              </Box>
              <Link to="/alerts" className="text-link">View rules →</Link>
            </Box>
            {alerts.length === 0 ? <EmptyState title="No alerts received" description="Configured rules are listed separately on the Alerts page." /> : (
              <Table size="small" className="data-table compact-table">
                <TableHead><TableRow><TableCell>EVENT</TableCell><TableCell>VEHICLE</TableCell><TableCell>GEOFENCE</TableCell><TableCell>TIME</TableCell></TableRow></TableHead>
                <TableBody>{alerts.slice(0, 5).map((item) => (
                  <TableRow key={item.event_id}>
                    <TableCell><Chip size="small" label={item.event_type} color={item.event_type === 'entry' ? 'success' : 'warning'} /></TableCell>
                    <TableCell title={item.vehicle.vehicle_number}>{item.vehicle.vehicle_number}</TableCell>
                    <TableCell title={item.geofence.geofence_name}>{item.geofence.geofence_name}</TableCell>
                    <TableCell className="tabular-number">{formatTime(item.timestamp)}</TableCell>
                  </TableRow>
                ))}</TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
        <Card className={!dataLoaded || data.violations.length === 0 ? 'recent-card-empty' : undefined}>
          <CardContent>
            <Box className="card-heading">
              <Box>
                <Typography variant="h3">Recent violations</Typography>
                <Typography variant="caption" color="text.secondary">Latest records returned by history API</Typography>
              </Box>
              <Link to="/violations" className="text-link">View history →</Link>
            </Box>
            {!dataLoaded ? <EmptyState title="Violation history unavailable" description="Connect to the backend to load persisted records." /> : data.violations.length === 0 ? <EmptyState title="No violations found" description="The violations endpoint returned no records." /> : (
              <Table size="small" className="data-table compact-table">
                <TableHead><TableRow><TableCell>EVENT</TableCell><TableCell>VEHICLE</TableCell><TableCell>GEOFENCE</TableCell><TableCell>TIME</TableCell></TableRow></TableHead>
                <TableBody>{data.violations.slice(0, 5).map((item) => (
                  <TableRow key={item.id}>
                    <TableCell><Chip size="small" label={item.event_type} variant="outlined" /></TableCell>
                    <TableCell title={item.vehicle_number}>{item.vehicle_number}</TableCell>
                    <TableCell title={item.geofence_name}>{item.geofence_name}</TableCell>
                    <TableCell className="tabular-number">{formatTime(item.timestamp)}</TableCell>
                  </TableRow>
                ))}</TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </Box>
    </Box>
  )
}

function isToday(value: string) {
  const date = new Date(value)
  const now = new Date()
  return date.getFullYear() === now.getFullYear() && date.getMonth() === now.getMonth() && date.getDate() === now.getDate()
}

function formatTime(value: string) {
  return new Date(value).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

function hourlyActivity(alerts: ReturnType<typeof useAppData>['alerts']) {
  const hours = Array.from({ length: 8 }, (_, index) => {
    const hour = new Date()
    hour.setMinutes(0, 0, 0)
    hour.setHours(hour.getHours() - (7 - index))
    return { date: hour, hour: hour.toLocaleTimeString([], { hour: '2-digit' }), events: 0 }
  })
  for (const alert of alerts) {
    const eventDate = new Date(alert.timestamp)
    const bucket = hours.find(({ date }) => date.getHours() === eventDate.getHours() && date.toDateString() === eventDate.toDateString())
    if (bucket) bucket.events += 1
  }
  return hours
}

function statusCounts(vehicles: Vehicle[]) {
  const counts = new Map<string, number>()
  for (const vehicle of vehicles) {
    const status = vehicle.status || 'Unknown'
    counts.set(status, (counts.get(status) ?? 0) + 1)
  }
  return Array.from(counts, ([status, count]) => ({ status, count }))
}
