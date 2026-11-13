import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material'
import AddAlertOutlined from '@mui/icons-material/AddAlertOutlined'
import ChevronLeftOutlined from '@mui/icons-material/ChevronLeftOutlined'
import ChevronRightOutlined from '@mui/icons-material/ChevronRightOutlined'
import FilterAltOutlined from '@mui/icons-material/FilterAltOutlined'
import RefreshOutlined from '@mui/icons-material/RefreshOutlined'
import { api, getErrorMessage } from '../api/client'
import { useAppData } from '../contexts/AppDataContext'
import { EmptyState, ErrorState, LoadingState } from '../components/Feedback'
import { PageHeader, PageAction } from '../components/PageHeader'
import { RecordId } from '../components/RecordId'
import { StatusLabel } from '../components/StatusLabel'
import { useApiRecovery } from '../hooks/useApiRecovery'
import { utcDateBoundary } from '../utils/dateRange'
import type { AlertHistoryEvent, AlertRule, Geofence, Vehicle } from '../types/api'

interface RuleFilters {
  geofence_id: string
  vehicle_id: string
  event_type: string
}

interface HistoryFilters {
  vehicle_id: string
  geofence_id: string
  event_type: '' | 'entry' | 'exit'
  start_date: string
  end_date: string
  limit: number
}

const initialRuleFilters: RuleFilters = { geofence_id: '', vehicle_id: '', event_type: '' }
const initialHistoryFilters: HistoryFilters = {
  vehicle_id: '',
  geofence_id: '',
  event_type: '',
  start_date: '',
  end_date: '',
  limit: 25,
}

export default function AlertsPage() {
  const [rules, setRules] = useState<AlertRule[]>([])
  const [geofences, setGeofences] = useState<Geofence[]>([])
  const [vehicles, setVehicles] = useState<Vehicle[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [stale, setStale] = useState(false)
  const [hasLoadedData, setHasLoadedData] = useState(false)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [geofenceID, setGeofenceID] = useState('')
  const [vehicleID, setVehicleID] = useState('')
  const [eventType, setEventType] = useState<'entry' | 'exit' | 'both'>('both')
  const [formError, setFormError] = useState('')
  const [saving, setSaving] = useState(false)
  const [updatingRule, setUpdatingRule] = useState('')
  const [ruleFilters, setRuleFilters] = useState(initialRuleFilters)
  const [historyFilters, setHistoryFilters] = useState(initialHistoryFilters)
  const [historyPage, setHistoryPage] = useState(1)
  const [history, setHistory] = useState<AlertHistoryEvent[]>([])
  const [historyTotal, setHistoryTotal] = useState(0)
  const [historyTotalPages, setHistoryTotalPages] = useState(0)
  const [historyLoading, setHistoryLoading] = useState(true)
  const [historyError, setHistoryError] = useState('')
  const [historyStale, setHistoryStale] = useState(false)
  const { alerts: liveAlerts } = useAppData()
  const hasLoaded = useRef(false)
  const historyHasLoaded = useRef(false)

  const load = useCallback(async () => {
    const [ruleResult, geofenceResult, vehicleResult] = await Promise.allSettled([
      api.alertRules({
        geofence_id: ruleFilters.geofence_id || undefined,
        vehicle_id: ruleFilters.vehicle_id || undefined,
        event_type: ruleFilters.event_type || undefined,
      }),
      api.geofences(),
      api.vehicles(),
    ])
    const failed = [ruleResult, geofenceResult, vehicleResult]
      .filter((item): item is PromiseRejectedResult => item.status === 'rejected')
    if (failed.length) {
      setError(failed.map((item) => getErrorMessage(item.reason)).join(' '))
      setStale(hasLoaded.current)
    } else {
      setError('')
      setStale(false)
      hasLoaded.current = true
      setHasLoadedData(true)
    }
    if (ruleResult.status === 'fulfilled') setRules(ruleResult.value.alerts ?? [])
    if (geofenceResult.status === 'fulfilled') setGeofences(geofenceResult.value.geofences ?? [])
    if (vehicleResult.status === 'fulfilled') setVehicles(vehicleResult.value.vehicles ?? [])
    setLoading(false)
  }, [ruleFilters])
  useEffect(() => { void load() }, [load])
  const loadHistory = useCallback(async () => {
    if (historyFilters.start_date && historyFilters.end_date && historyFilters.start_date > historyFilters.end_date) {
      setHistoryError('Start date must be on or before end date.')
      setHistoryLoading(false)
      return
    }
    setHistoryLoading(true)
    try {
      const response = await api.alertHistory({
        vehicle_id: historyFilters.vehicle_id || undefined,
        geofence_id: historyFilters.geofence_id || undefined,
        event_type: historyFilters.event_type || undefined,
        start_date: utcDateBoundary(historyFilters.start_date, 'start'),
        end_date: utcDateBoundary(historyFilters.end_date, 'end'),
        page: historyPage,
        limit: historyFilters.limit,
      })
      setHistory(response.alerts ?? [])
      setHistoryTotal(response.total_count ?? 0)
      setHistoryTotalPages(response.total_pages ?? 0)
      setHistoryError('')
      setHistoryStale(false)
      historyHasLoaded.current = true
    } catch (reason) {
      setHistoryError(getErrorMessage(reason))
      setHistoryStale(historyHasLoaded.current)
    } finally {
      setHistoryLoading(false)
    }
  }, [historyFilters, historyPage])
  const latestLiveAlertID = liveAlerts[0]?.event_id
  useEffect(() => { void loadHistory() }, [loadHistory, latestLiveAlertID])
  const reload = useCallback(async () => {
    await Promise.all([load(), loadHistory()])
  }, [load, loadHistory])
  const apiOffline = useApiRecovery(reload)
  useEffect(() => {
    if (apiOffline && hasLoadedData) setStale(true)
    if (apiOffline && historyHasLoaded.current) setHistoryStale(true)
  }, [apiOffline, hasLoadedData])
  const displayError = error || (stale && hasLoadedData
    ? apiOffline ? 'API is offline.' : 'Refreshing with the last successful data.'
    : '')
  const dataIsStale = stale || (apiOffline && hasLoadedData)

  const selectedGeofence = useMemo(() => geofences.find((item) => item.id === geofenceID), [geofences, geofenceID])
  const save = async () => {
    if (!geofenceID) {
      setFormError('Select a geofence for this rule.')
      return
    }
    setSaving(true)
    setFormError('')
    try {
      await api.configureAlert({
        geofence_id: geofenceID,
        ...(vehicleID ? { vehicle_id: vehicleID } : {}),
        event_type: eventType,
      })
      setDialogOpen(false)
      setGeofenceID('')
      setVehicleID('')
      setEventType('both')
      await load()
    } catch (reason) {
      setFormError(getErrorMessage(reason))
    } finally {
      setSaving(false)
    }
  }
  const updateHistoryFilter = <K extends keyof HistoryFilters>(key: K, value: HistoryFilters[K]) => {
    setHistoryFilters((current) => ({ ...current, [key]: value }))
    setHistoryPage(1)
  }
  const clearHistoryFilters = () => {
    setHistoryFilters(initialHistoryFilters)
    setHistoryPage(1)
  }
  const toggleRule = async (rule: AlertRule) => {
    setUpdatingRule(rule.alert_id)
    try {
      const response = await api.updateAlertStatus(rule.alert_id, rule.status === 'active' ? 'inactive' : 'active')
      setRules((current) => current.map((item) =>
        item.alert_id === rule.alert_id ? { ...item, status: response.status } : item,
      ))
      await load()
    } catch (reason) {
      setError(getErrorMessage(reason))
    } finally {
      setUpdatingRule('')
    }
  }

  if (loading) return <LoadingState label="Loading alert configuration" />
  return (
    <Box className="page-stack">
      <PageHeader
        eyebrow="EVENT CONFIGURATION"
        title="Alerts"
        description="Configured rules and generated live events are shown separately."
        action={<PageAction startIcon={<AddAlertOutlined />} onClick={() => setDialogOpen(true)}>Configure rule</PageAction>}
      />
      {displayError && <ErrorState message={displayError} stale={dataIsStale} onRetry={() => void load()} />}
      <Alert severity="info" variant="outlined">
        This list contains configured alert rules from GET /alerts. It is not a history of generated alert events.
      </Alert>
      <Card>
        <CardContent>
          <Box className="card-heading">
            <Box>
              <Typography variant="h3">Configured rules</Typography>
              <Typography variant="caption" color="text.secondary">{rules.length} rules returned by the API</Typography>
            </Box>
          </Box>
          <Box className="alert-filter-grid">
            <FormControl size="small">
              <InputLabel id="rule-geofence-filter-label">Geofence</InputLabel>
              <Select labelId="rule-geofence-filter-label" label="Geofence" value={ruleFilters.geofence_id} onChange={(event) => setRuleFilters((current) => ({ ...current, geofence_id: event.target.value }))}>
                <MenuItem value="">All geofences</MenuItem>
                {geofences.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl size="small">
              <InputLabel id="rule-vehicle-filter-label">Vehicle</InputLabel>
              <Select labelId="rule-vehicle-filter-label" label="Vehicle" value={ruleFilters.vehicle_id} onChange={(event) => setRuleFilters((current) => ({ ...current, vehicle_id: event.target.value }))}>
                <MenuItem value="">All vehicles</MenuItem>
                {vehicles.map((item) => <MenuItem key={item.id} value={item.id}>{item.vehicle_number}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl size="small">
              <InputLabel id="rule-event-filter-label">Event type</InputLabel>
              <Select labelId="rule-event-filter-label" label="Event type" value={ruleFilters.event_type} onChange={(event) => setRuleFilters((current) => ({ ...current, event_type: event.target.value }))}>
                <MenuItem value="">All event types</MenuItem>
                <MenuItem value="entry">Entry</MenuItem>
                <MenuItem value="exit">Exit</MenuItem>
                <MenuItem value="both">Entry and exit</MenuItem>
              </Select>
            </FormControl>
          </Box>
          {rules.length === 0 ? <EmptyState title={displayError ? 'Alert rules unavailable' : 'No alert rules configured'} description={displayError ? 'Connect to the backend to load configured rules.' : 'Create a rule to receive matching geofence entry and exit events.'} /> : (
            <Box className="table-overflow">
              <Table className="data-table alert-rules-table">
                <TableHead><TableRow><TableCell>RULE</TableCell><TableCell>GEOFENCE</TableCell><TableCell>VEHICLE</TableCell><TableCell>EVENT</TableCell><TableCell>STATUS</TableCell><TableCell>CREATED</TableCell><TableCell>ACTION</TableCell></TableRow></TableHead>
                <TableBody>{rules.map((rule) => (
                  <TableRow key={rule.alert_id} hover>
                    <TableCell><RecordId value={rule.alert_id} /></TableCell>
                    <TableCell>
                      <Typography noWrap title={rule.geofence_name} sx={{ fontWeight: 600 }}>{rule.geofence_name}</Typography>
                      <RecordId value={rule.geofence_id} />
                    </TableCell>
                    <TableCell>
                      {rule.vehicle_id === null ? <Chip size="small" variant="outlined" label="All vehicles" /> : (
                        <><Typography variant="body2" noWrap title={rule.vehicle_number ?? undefined}>{rule.vehicle_number}</Typography><RecordId value={rule.vehicle_id} /></>
                      )}
                    </TableCell>
                    <TableCell><Chip size="small" label={rule.event_type} variant="outlined" /></TableCell>
                    <TableCell><StatusLabel status={rule.status} /></TableCell>
                    <TableCell className="tabular-number">{new Date(rule.created_at).toLocaleString()}</TableCell>
                    <TableCell>
                      <Button size="small" disabled={updatingRule === rule.alert_id} onClick={() => void toggleRule(rule)}>
                        {updatingRule === rule.alert_id ? 'Saving…' : rule.status === 'active' ? 'Deactivate' : 'Activate'}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}</TableBody>
              </Table>
            </Box>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardContent>
          <Box className="card-heading">
            <Box>
              <Typography variant="h3">Recent generated alerts</Typography>
              <Typography variant="caption" color="text.secondary">Events received over WebSocket in this browser session</Typography>
            </Box>
            <Chip size="small" label={`${liveAlerts.length} session events`} variant="outlined" />
          </Box>
          {liveAlerts.length === 0 ? <EmptyState title="No live events received" description="Events are delivered when a transition matches an active configured rule." /> : (
            <Stack spacing={0}>
              {liveAlerts.slice(0, 20).map((item) => (
                <Box key={item.event_id} className="live-alert-row">
                  <Box className={`event-marker ${item.event_type}`} />
                  <Box className="live-alert-main">
                    <Typography variant="body2" sx={{ fontWeight: 600 }}>{item.event_type === 'entry' ? 'Vehicle entered' : 'Vehicle exited'} · {item.geofence.geofence_name}</Typography>
                    <Typography variant="caption" color="text.secondary">{item.vehicle.vehicle_number} · {item.vehicle.driver_name}</Typography>
                    <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                      {item.location.latitude.toFixed(5)}, {item.location.longitude.toFixed(5)} · {item.geofence.category.replaceAll('_', ' ')}
                    </Typography>
                  </Box>
                  <Typography variant="caption" className="tabular-number">{new Date(item.timestamp).toLocaleString()}</Typography>
                </Box>
              ))}
            </Stack>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardContent>
          <Box className="card-heading">
            <Box>
              <Typography variant="h3">Alert history</Typography>
              <Typography variant="caption" color="text.secondary">{historyTotal.toLocaleString()} matching persisted alerts · newest first</Typography>
            </Box>
            <Button startIcon={<RefreshOutlined />} onClick={() => void loadHistory()} disabled={historyLoading}>Refresh history</Button>
          </Box>
          {historyError && <ErrorState message={historyError} stale={historyStale} onRetry={() => void loadHistory()} />}
          <Box className="alert-history-filters">
            <FormControl size="small">
              <InputLabel id="history-vehicle-label">Vehicle</InputLabel>
              <Select labelId="history-vehicle-label" label="Vehicle" value={historyFilters.vehicle_id} onChange={(event) => updateHistoryFilter('vehicle_id', event.target.value)}>
                <MenuItem value="">All vehicles</MenuItem>
                {vehicles.map((item) => <MenuItem key={item.id} value={item.id}>{item.vehicle_number}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl size="small">
              <InputLabel id="history-geofence-label">Geofence</InputLabel>
              <Select labelId="history-geofence-label" label="Geofence" value={historyFilters.geofence_id} onChange={(event) => updateHistoryFilter('geofence_id', event.target.value)}>
                <MenuItem value="">All geofences</MenuItem>
                {geofences.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl size="small">
              <InputLabel id="history-event-label">Event</InputLabel>
              <Select labelId="history-event-label" label="Event" value={historyFilters.event_type} onChange={(event) => updateHistoryFilter('event_type', event.target.value as HistoryFilters['event_type'])}>
                <MenuItem value="">Entry and exit</MenuItem>
                <MenuItem value="entry">Entry</MenuItem>
                <MenuItem value="exit">Exit</MenuItem>
              </Select>
            </FormControl>
            <TextField label="Start date" type="date" size="small" slotProps={{ inputLabel: { shrink: true } }} value={historyFilters.start_date} onChange={(event) => updateHistoryFilter('start_date', event.target.value)} />
            <TextField label="End date" type="date" size="small" slotProps={{ inputLabel: { shrink: true } }} value={historyFilters.end_date} onChange={(event) => updateHistoryFilter('end_date', event.target.value)} />
            <FormControl size="small">
              <InputLabel id="history-limit-label">Rows</InputLabel>
              <Select labelId="history-limit-label" label="Rows" value={historyFilters.limit} onChange={(event) => updateHistoryFilter('limit', Number(event.target.value))}>
                {[25, 50, 100].map((limit) => <MenuItem key={limit} value={limit}>{limit}</MenuItem>)}
              </Select>
            </FormControl>
            <Button onClick={clearHistoryFilters} startIcon={<FilterAltOutlined />}>Clear filters</Button>
          </Box>
          {historyLoading ? <LoadingState label="Loading alert history" /> : history.length === 0 ? (
            <EmptyState title={historyError ? 'Alert history unavailable' : 'No generated alerts found'} description={historyError ? 'Connect to the backend to load persisted alerts.' : 'No events match these filters.'} />
          ) : (
            <Box className="table-overflow">
              <Table className="data-table alert-history-table">
                <TableHead><TableRow><TableCell>EVENT</TableCell><TableCell>VEHICLE</TableCell><TableCell>GEOFENCE</TableCell><TableCell>LOCATION</TableCell><TableCell>TIMESTAMP</TableCell><TableCell>EVENT ID</TableCell></TableRow></TableHead>
                <TableBody>{history.map((item) => (
                  <TableRow key={item.event_id} hover>
                    <TableCell><StatusLabel status={item.event_type} /></TableCell>
                    <TableCell>
                      <Typography variant="body2" sx={{ fontWeight: 600 }}>{item.vehicle.vehicle_number}</Typography>
                      <Typography variant="caption" color="text.secondary">{item.vehicle.driver_name}</Typography>
                    </TableCell>
                    <TableCell>
                      <Typography variant="body2" sx={{ fontWeight: 600 }}>{item.geofence.geofence_name}</Typography>
                      <Typography variant="caption" color="text.secondary">{item.geofence.category.replaceAll('_', ' ')}</Typography>
                    </TableCell>
                    <TableCell className="tabular-number">{item.location.latitude.toFixed(5)}, {item.location.longitude.toFixed(5)}</TableCell>
                    <TableCell className="tabular-number">{new Date(item.timestamp).toLocaleString()}</TableCell>
                    <TableCell><RecordId value={item.event_id} /></TableCell>
                  </TableRow>
                ))}</TableBody>
              </Table>
            </Box>
          )}
          <Box className="pagination-controls">
            <Button startIcon={<ChevronLeftOutlined />} disabled={historyLoading || historyPage <= 1} onClick={() => setHistoryPage((page) => page - 1)}>Previous</Button>
            <Typography variant="body2" aria-live="polite">Page {historyPage}{historyTotalPages > 0 ? ` of ${historyTotalPages}` : ''}</Typography>
            <Button endIcon={<ChevronRightOutlined />} disabled={historyLoading || !historyTotalPages || historyPage >= historyTotalPages} onClick={() => setHistoryPage((page) => page + 1)}>Next</Button>
          </Box>
        </CardContent>
      </Card>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} fullWidth maxWidth="sm">
        <DialogTitle>Configure alert rule</DialogTitle>
        <DialogContent>
          <Stack spacing={2} className="alert-form">
            <FormControl fullWidth required>
              <InputLabel id="alert-geofence-label">Geofence</InputLabel>
              <Select labelId="alert-geofence-label" label="Geofence" value={geofenceID} onChange={(event) => setGeofenceID(event.target.value)}>
                {geofences.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl fullWidth>
              <InputLabel id="alert-vehicle-label">Vehicle scope</InputLabel>
              <Select labelId="alert-vehicle-label" label="Vehicle scope" value={vehicleID} onChange={(event) => setVehicleID(event.target.value)}>
                <MenuItem value="">All vehicles</MenuItem>
                {vehicles.map((item) => <MenuItem key={item.id} value={item.id}>{item.vehicle_number} · {item.driver_name}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl fullWidth>
              <InputLabel id="alert-event-label">Event type</InputLabel>
              <Select labelId="alert-event-label" label="Event type" value={eventType} onChange={(event) => setEventType(event.target.value as typeof eventType)}>
                <MenuItem value="entry">Entry</MenuItem>
                <MenuItem value="exit">Exit</MenuItem>
                <MenuItem value="both">Entry and exit</MenuItem>
              </Select>
            </FormControl>
            {selectedGeofence && <Typography variant="caption" color="text.secondary">Rule applies to {vehicleID ? vehicles.find((item) => item.id === vehicleID)?.vehicle_number : 'all vehicles'} at {selectedGeofence.name}.</Typography>}
            {formError && <Alert severity="error">{formError}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => void save()} disabled={saving || geofences.length === 0}>{saving ? 'Saving…' : 'Save rule'}</Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
