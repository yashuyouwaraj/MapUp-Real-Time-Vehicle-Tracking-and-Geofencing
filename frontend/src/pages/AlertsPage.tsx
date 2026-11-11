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
  Typography,
} from '@mui/material'
import AddAlertOutlined from '@mui/icons-material/AddAlertOutlined'
import { api, getErrorMessage } from '../api/client'
import { useAppData } from '../contexts/AppDataContext'
import { EmptyState, ErrorState, LoadingState } from '../components/Feedback'
import { PageHeader, PageAction } from '../components/PageHeader'
import { RecordId } from '../components/RecordId'
import { StatusLabel } from '../components/StatusLabel'
import { useApiRecovery } from '../hooks/useApiRecovery'
import type { AlertRule, Geofence, Vehicle } from '../types/api'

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
  const { alerts: liveAlerts } = useAppData()
  const hasLoaded = useRef(false)

  const load = useCallback(async () => {
    const [ruleResult, geofenceResult, vehicleResult] = await Promise.allSettled([
      api.alertRules(),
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
  }, [])
  useEffect(() => { void load() }, [load])
  const apiOffline = useApiRecovery(load)
  useEffect(() => {
    if (apiOffline && hasLoadedData) setStale(true)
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
          {rules.length === 0 ? <EmptyState title={displayError ? 'Alert rules unavailable' : 'No alert rules configured'} description={displayError ? 'Connect to the backend to load configured rules.' : 'Create a rule to receive matching geofence entry and exit events.'} /> : (
            <Table className="data-table alert-rules-table">
              <TableHead><TableRow><TableCell>RULE</TableCell><TableCell>GEOFENCE</TableCell><TableCell>VEHICLE</TableCell><TableCell>EVENT</TableCell><TableCell>STATUS</TableCell><TableCell>CREATED</TableCell></TableRow></TableHead>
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
                </TableRow>
              ))}</TableBody>
            </Table>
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
                  </Box>
                  <Typography variant="caption" className="tabular-number">{new Date(item.timestamp).toLocaleString()}</Typography>
                </Box>
              ))}
            </Stack>
          )}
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
