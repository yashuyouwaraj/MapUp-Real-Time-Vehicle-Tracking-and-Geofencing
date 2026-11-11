import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  InputAdornment,
  Snackbar,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material'
import AddOutlined from '@mui/icons-material/AddOutlined'
import SearchOutlined from '@mui/icons-material/SearchOutlined'
import VisibilityOutlined from '@mui/icons-material/VisibilityOutlined'
import { api, getErrorMessage } from '../api/client'
import { EmptyState, ErrorState, LoadingState } from '../components/Feedback'
import { PageHeader, PageAction } from '../components/PageHeader'
import { RecordId } from '../components/RecordId'
import { StatusLabel } from '../components/StatusLabel'
import { useApiRecovery } from '../hooks/useApiRecovery'
import type { CreateVehicleRequest, Vehicle, VehicleLocationResponse } from '../types/api'

const emptyForm: CreateVehicleRequest = { vehicle_number: '', driver_name: '', vehicle_type: '', phone: '' }

export default function VehiclesPage() {
  const [vehicles, setVehicles] = useState<Vehicle[]>([])
  const [locations, setLocations] = useState<Record<string, VehicleLocationResponse>>({})
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [stale, setStale] = useState(false)
  const [hasLoadedData, setHasLoadedData] = useState(false)
  const [search, setSearch] = useState('')
  const [form, setForm] = useState(emptyForm)
  const [formError, setFormError] = useState('')
  const [formOpen, setFormOpen] = useState(false)
  const [saving, setSaving] = useState(false)
  const [selected, setSelected] = useState<Vehicle | null>(null)
  const [toast, setToast] = useState('')
  const hasLoaded = useRef(false)

  const load = useCallback(async () => {
    try {
      const response = await api.vehicles()
      setError('')
      const list = response.vehicles ?? []
      setVehicles(list)
      const latest = await Promise.allSettled(list.map((vehicle) => api.vehicleLocation(vehicle.id)))
      setLocations((current) => {
        const validIDs = new Set(list.map((vehicle) => vehicle.id))
        const next = Object.fromEntries(Object.entries(current).filter(([id]) => validIDs.has(id)))
        for (const result of latest) {
          if (result.status === 'fulfilled') next[result.value.vehicle_id] = result.value
        }
        return next
      })
      const failed = latest.find((result): result is PromiseRejectedResult => result.status === 'rejected')
      if (failed) {
        setError(getErrorMessage(failed.reason))
        setStale(hasLoaded.current)
      } else {
        hasLoaded.current = true
        setHasLoadedData(true)
        setError('')
        setStale(false)
      }
    } catch (reason) {
      setError(getErrorMessage(reason))
      setStale(hasLoaded.current)
    } finally {
      setLoading(false)
    }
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

  const filtered = useMemo(() => vehicles.filter((vehicle) =>
    [vehicle.vehicle_number, vehicle.driver_name, vehicle.vehicle_type, vehicle.phone]
      .some((value) => value.toLowerCase().includes(search.toLowerCase())),
  ), [vehicles, search])

  const updateForm = (key: keyof CreateVehicleRequest, value: string) => {
    setForm((current) => ({ ...current, [key]: value }))
  }
  const save = async () => {
    if (Object.values(form).some((value) => !value.trim())) {
      setFormError('Complete all required vehicle details.')
      return
    }
    setSaving(true)
    setFormError('')
    try {
      await api.createVehicle({
        vehicle_number: form.vehicle_number.trim(),
        driver_name: form.driver_name.trim(),
        vehicle_type: form.vehicle_type.trim(),
        phone: form.phone.trim(),
      })
      setFormOpen(false)
      setForm(emptyForm)
      setToast('Vehicle registered.')
      await load()
    } catch (reason) {
      setFormError(getErrorMessage(reason))
    } finally {
      setSaving(false)
    }
  }

  if (loading) return <LoadingState label="Loading vehicle registry" />
  return (
    <Box className="page-stack">
      <PageHeader
        eyebrow="ASSET REGISTRY"
        title="Vehicles"
        description="Review registered fleet assets and their latest reported positions."
        action={<PageAction startIcon={<AddOutlined />} onClick={() => setFormOpen(true)}>Register vehicle</PageAction>}
      />
      {displayError && <ErrorState message={displayError} stale={dataIsStale} onRetry={() => void load()} />}
      <Card>
        <CardContent>
          <Box className="table-toolbar">
            <Box>
              <Typography variant="h3">Vehicle registry</Typography>
              <Typography variant="caption" color="text.secondary">{vehicles.length} vehicles returned by the API</Typography>
            </Box>
            <TextField
              label="Search fleet"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              size="small"
              className="table-search"
              slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchOutlined fontSize="small" /></InputAdornment> } }}
            />
          </Box>
          {filtered.length === 0 ? <EmptyState title={displayError ? 'Vehicle data unavailable' : vehicles.length ? 'No matching vehicles' : 'No vehicles registered'} description={displayError ? 'Connect to the backend to load the fleet registry.' : vehicles.length ? 'Try another vehicle number, driver, type or phone.' : 'Register a vehicle to populate the fleet registry.'} /> : (
            <Table className="data-table vehicle-registry-table">
              <TableHead><TableRow><TableCell>VEHICLE</TableCell><TableCell>DRIVER</TableCell><TableCell>TYPE</TableCell><TableCell>PHONE</TableCell><TableCell>STATUS</TableCell><TableCell>LATEST LOCATION</TableCell><TableCell /></TableRow></TableHead>
              <TableBody>{filtered.map((vehicle) => {
                const location = locations[vehicle.id]?.current_location
                return (
                  <TableRow key={vehicle.id} hover>
                    <TableCell>
                      <Typography noWrap title={vehicle.vehicle_number} sx={{ fontWeight: 650 }}>{vehicle.vehicle_number}</Typography>
                      <RecordId value={vehicle.id} />
                    </TableCell>
                    <TableCell>{vehicle.driver_name}</TableCell>
                    <TableCell>{vehicle.vehicle_type}</TableCell>
                    <TableCell>{vehicle.phone}</TableCell>
                    <TableCell><StatusLabel status={vehicle.status} /></TableCell>
                    <TableCell>{location ? <span className="tabular-number">{location.latitude.toFixed(4)}, {location.longitude.toFixed(4)}</span> : <Typography variant="caption" color="text.secondary">Not reported</Typography>}</TableCell>
                    <TableCell>
                      <Tooltip title="View vehicle details">
                        <IconButton aria-label={`View ${vehicle.vehicle_number}`} onClick={() => setSelected(vehicle)} size="small"><VisibilityOutlined /></IconButton>
                      </Tooltip>
                    </TableCell>
                  </TableRow>
                )
              })}</TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <Dialog open={formOpen} onClose={() => setFormOpen(false)} fullWidth maxWidth="sm">
        <DialogTitle>Register vehicle</DialogTitle>
        <DialogContent>
          <Box className="form-grid">
            <TextField label="Vehicle number" value={form.vehicle_number} onChange={(event) => updateForm('vehicle_number', event.target.value)} required autoFocus />
            <TextField label="Driver name" value={form.driver_name} onChange={(event) => updateForm('driver_name', event.target.value)} required />
            <TextField label="Vehicle type" value={form.vehicle_type} onChange={(event) => updateForm('vehicle_type', event.target.value)} placeholder="Truck, car, van…" required />
            <TextField label="Phone" value={form.phone} onChange={(event) => updateForm('phone', event.target.value)} required />
            {formError && <Alert severity="error" className="form-full">{formError}</Alert>}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setFormOpen(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => void save()} disabled={saving}>{saving ? 'Saving…' : 'Register vehicle'}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={selected !== null} onClose={() => setSelected(null)} fullWidth maxWidth="sm">
        <DialogTitle>{selected?.vehicle_number}</DialogTitle>
        <DialogContent>
          {selected && (
            <Box className="detail-grid">
              <Detail label="Driver" value={selected.driver_name} />
              <Detail label="Vehicle type" value={selected.vehicle_type} />
              <Detail label="Phone" value={selected.phone} />
              <Detail label="Status" value={selected.status} />
              <Detail label="Registered" value={new Date(selected.created_at).toLocaleString()} />
              <Detail
                label="Latest location"
                value={locations[selected.id]?.current_location
                  ? `${locations[selected.id].current_location?.latitude}, ${locations[selected.id].current_location?.longitude} · ${new Date(locations[selected.id].current_location!.timestamp).toLocaleString()}`
                  : 'No location reported'}
              />
            </Box>
          )}
        </DialogContent>
        <DialogActions><Button onClick={() => setSelected(null)}>Close</Button></DialogActions>
      </Dialog>
      <Snackbar open={Boolean(toast)} autoHideDuration={4000} onClose={() => setToast('')} message={toast} />
    </Box>
  )
}

function Detail({ label, value }: { label: string; value: string }) {
  return <Box><Typography variant="caption" color="text.secondary">{label}</Typography><Typography variant="body2">{value}</Typography></Box>
}
