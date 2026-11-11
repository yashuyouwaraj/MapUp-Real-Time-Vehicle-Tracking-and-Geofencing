import { useCallback, useEffect, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material'
import FilterAltOutlined from '@mui/icons-material/FilterAltOutlined'
import { api, getErrorMessage } from '../api/client'
import { EmptyState, ErrorState, LoadingState } from '../components/Feedback'
import { PageHeader } from '../components/PageHeader'
import { StatusLabel } from '../components/StatusLabel'
import type { Geofence, Vehicle, Violation } from '../types/api'

interface Filters {
  vehicle_id: string
  geofence_id: string
  start_date: string
  end_date: string
  limit: number
}
const initialFilters: Filters = { vehicle_id: '', geofence_id: '', start_date: '', end_date: '', limit: 50 }

export default function ViolationsPage() {
  const [filters, setFilters] = useState<Filters>(initialFilters)
  const [applied, setApplied] = useState<Filters>(initialFilters)
  const [violations, setViolations] = useState<Violation[]>([])
  const [totalCount, setTotalCount] = useState(0)
  const [vehicles, setVehicles] = useState<Vehicle[]>([])
  const [geofences, setGeofences] = useState<Geofence[]>([])
  const [loading, setLoading] = useState(true)
  const [loadingFilters, setLoadingFilters] = useState(false)
  const [error, setError] = useState('')

  const loadFilters = useCallback(async () => {
    const [vehicleResult, geofenceResult] = await Promise.allSettled([api.vehicles(), api.geofences()])
    if (vehicleResult.status === 'fulfilled') setVehicles(vehicleResult.value.vehicles ?? [])
    if (geofenceResult.status === 'fulfilled') setGeofences(geofenceResult.value.geofences ?? [])
  }, [])
  const loadViolations = useCallback(async (query: Filters) => {
    setLoadingFilters(true)
    try {
      const response = await api.violations({
        vehicle_id: query.vehicle_id || undefined,
        geofence_id: query.geofence_id || undefined,
        start_date: query.start_date || undefined,
        end_date: query.end_date || undefined,
        limit: query.limit,
      })
      setError('')
      setViolations(response.violations ?? [])
      setTotalCount(response.total_count ?? 0)
      setApplied(query)
    } catch (reason) {
      setError(getErrorMessage(reason))
    } finally {
      setLoading(false)
      setLoadingFilters(false)
    }
  }, [])
  useEffect(() => {
    void loadFilters()
    void loadViolations(initialFilters)
  }, [loadFilters, loadViolations])

  const update = (key: keyof Filters, value: string | number) => setFilters((current) => ({ ...current, [key]: value }))
  const apply = () => {
    if (filters.start_date && filters.end_date && filters.start_date > filters.end_date) {
      setError('Start date must be on or before end date.')
      return
    }
    void loadViolations(filters)
  }
  const clear = () => {
    setFilters(initialFilters)
    void loadViolations(initialFilters)
  }
  const filteredCountText = violations.length === 0 ? '0 displayed' : `${violations.length} displayed`

  if (loading) return <LoadingState label="Loading violation history" />
  return (
    <Box className="page-stack">
      <PageHeader
        eyebrow="COMPLIANCE & EVENTS"
        title="Violations history"
        description="Search persisted geofence transition records returned by the history API."
        action={<Typography className="count-badge"><strong>{totalCount.toLocaleString()}</strong><span>Total matching</span></Typography>}
      />
      {error && <ErrorState message={error} onRetry={() => void loadViolations(applied)} />}
      <Card>
        <CardContent>
          <Box className="card-heading">
            <Box>
              <Typography variant="h3">Filters</Typography>
              <Typography variant="caption" color="text.secondary">Each filter can be used independently or together.</Typography>
            </Box>
          </Box>
          <Box className="violation-filters">
            <FormControl size="small">
              <InputLabel id="violation-vehicle-label">Vehicle</InputLabel>
              <Select labelId="violation-vehicle-label" label="Vehicle" value={filters.vehicle_id} onChange={(event) => update('vehicle_id', event.target.value)}>
                <MenuItem value="">All vehicles</MenuItem>
                {vehicles.map((item) => <MenuItem key={item.id} value={item.id}>{item.vehicle_number}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl size="small">
              <InputLabel id="violation-geofence-label">Geofence</InputLabel>
              <Select labelId="violation-geofence-label" label="Geofence" value={filters.geofence_id} onChange={(event) => update('geofence_id', event.target.value)}>
                <MenuItem value="">All geofences</MenuItem>
                {geofences.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}
              </Select>
            </FormControl>
            <TextField label="Start date" type="date" slotProps={{ inputLabel: { shrink: true } }} value={filters.start_date} onChange={(event) => update('start_date', event.target.value)} />
            <TextField label="End date" type="date" slotProps={{ inputLabel: { shrink: true } }} value={filters.end_date} onChange={(event) => update('end_date', event.target.value)} />
            <FormControl size="small">
              <InputLabel id="violation-limit-label">Max rows</InputLabel>
              <Select labelId="violation-limit-label" label="Max rows" value={filters.limit} onChange={(event) => update('limit', Number(event.target.value))}>
                {[50, 100, 250, 500].map((limit) => <MenuItem key={limit} value={limit}>{limit}</MenuItem>)}
              </Select>
            </FormControl>
            <Box className="filter-actions">
              <Button variant="contained" startIcon={<FilterAltOutlined />} onClick={apply} disabled={loadingFilters}>Apply</Button>
              <Button onClick={clear} disabled={loadingFilters}>Clear</Button>
            </Box>
          </Box>
        </CardContent>
      </Card>

      <Card>
        <CardContent>
          <Box className="card-heading">
            <Box>
              <Typography variant="h3">Violation records</Typography>
              <Typography variant="caption" color="text.secondary">{filteredCountText} · newest first · limit {applied.limit}</Typography>
            </Box>
            <Typography variant="body2" color="text.secondary">Total matching: <strong className="tabular-number">{totalCount.toLocaleString()}</strong></Typography>
          </Box>
          {loadingFilters ? <LoadingState label="Applying violation filters" /> : violations.length === 0 ? <EmptyState title={error ? 'Violation history unavailable' : 'No violations found'} description={error ? 'Connect to the backend to load matching records.' : 'No records match the selected filters.'} /> : (
            <Box className="table-overflow">
              <Table className="data-table">
                <TableHead><TableRow><TableCell>EVENT</TableCell><TableCell>VEHICLE</TableCell><TableCell>GEOFENCE</TableCell><TableCell>LOCATION</TableCell><TableCell>TIMESTAMP</TableCell><TableCell>RECORD ID</TableCell></TableRow></TableHead>
                <TableBody>{violations.map((item) => (
                  <TableRow key={item.id} hover>
                    <TableCell><StatusLabel status={item.event_type} /></TableCell>
                    <TableCell><Typography sx={{ fontWeight: 600 }}>{item.vehicle_number}</Typography><Typography variant="caption" color="text.secondary" className="mono-id">{item.vehicle_id}</Typography></TableCell>
                    <TableCell><Typography sx={{ fontWeight: 600 }}>{item.geofence_name}</Typography><Typography variant="caption" color="text.secondary" className="mono-id">{item.geofence_id}</Typography></TableCell>
                    <TableCell className="tabular-number">{item.latitude.toFixed(5)}, {item.longitude.toFixed(5)}</TableCell>
                    <TableCell className="tabular-number">{new Date(item.timestamp).toLocaleString()}</TableCell>
                    <TableCell className="mono-id">{item.id}</TableCell>
                  </TableRow>
                ))}</TableBody>
              </Table>
            </Box>
          )}
        </CardContent>
      </Card>
      <Alert severity="info" variant="outlined">
        The API returns at most {applied.limit} rows. The total_count value is shown separately from the rows currently displayed.
      </Alert>
    </Box>
  )
}
