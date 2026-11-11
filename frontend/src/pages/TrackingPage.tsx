import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Card,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from '@mui/material'
import AddLocationOutlined from '@mui/icons-material/AddLocationOutlined'
import RefreshOutlined from '@mui/icons-material/RefreshOutlined'
import { api, getErrorMessage } from '../api/client'
import { MapView, type MappedVehicle } from '../components/MapView'
import { EmptyState, ErrorState, LoadingState } from '../components/Feedback'
import { PageHeader } from '../components/PageHeader'
import type { Geofence, Vehicle, VehicleLocationResponse } from '../types/api'

export default function TrackingPage() {
  const [vehicles, setVehicles] = useState<Vehicle[]>([])
  const [geofences, setGeofences] = useState<Geofence[]>([])
  const [locations, setLocations] = useState<VehicleLocationResponse[]>([])
  const [selectedID, setSelectedID] = useState('')
  const [search, setSearch] = useState('')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState('')
  const [lastRefresh, setLastRefresh] = useState<Date | null>(null)
  const [locationDialogOpen, setLocationDialogOpen] = useState(false)
  const [locationVehicleID, setLocationVehicleID] = useState('')
  const [latitude, setLatitude] = useState('')
  const [longitude, setLongitude] = useState('')
  const [locationTimestamp, setLocationTimestamp] = useState(() => toLocalDateTimeValue(new Date().toISOString()))
  const [locationError, setLocationError] = useState('')
  const [locationSuccess, setLocationSuccess] = useState('')
  const [locationSaving, setLocationSaving] = useState(false)

  const refreshLocations = useCallback(async (vehicleList: Vehicle[]) => {
    if (vehicleList.length === 0) {
      setLocations([])
      setLastRefresh(new Date())
      return
    }
    setRefreshing(true)
    const results = await Promise.allSettled(vehicleList.map((vehicle) => api.vehicleLocation(vehicle.id)))
    setLocations(results.flatMap((result) => result.status === 'fulfilled' ? [result.value] : []))
    if (results.every((result) => result.status === 'rejected')) setError('Could not load vehicle locations. Check that location updates have been received.')
    else setError('')
    setLastRefresh(new Date())
    setRefreshing(false)
  }, [])

  const loadBase = useCallback(async () => {
    try {
      const [vehicleResponse, geofenceResponse] = await Promise.all([api.vehicles(), api.geofences()])
      setError('')
      const list = vehicleResponse.vehicles ?? []
      setVehicles(list)
      setGeofences(geofenceResponse.geofences ?? [])
      if (list.length > 0) setSelectedID((current) => current && list.some((item) => item.id === current) ? current : list[0].id)
      await refreshLocations(list)
    } catch (reason) {
      setError(getErrorMessage(reason))
    } finally {
      setLoading(false)
    }
  }, [refreshLocations])

  useEffect(() => { void loadBase() }, [loadBase])
  useEffect(() => {
    if (!vehicles.length) return undefined
    const timer = window.setInterval(() => { void refreshLocations(vehicles) }, 15_000)
    return () => window.clearInterval(timer)
  }, [vehicles, refreshLocations])

  const mappedVehicles = useMemo<MappedVehicle[]>(() => locations.flatMap((location) =>
    location.current_location ? [{ vehicle: location, location: location.current_location }] : [],
  ), [locations])
  const filteredVehicles = useMemo(() => vehicles.filter((vehicle) =>
    vehicle.vehicle_number.toLowerCase().includes(search.toLowerCase()) ||
    vehicle.driver_name.toLowerCase().includes(search.toLowerCase()),
  ), [vehicles, search])
  const selected = locations.find((item) => item.vehicle_id === selectedID)

  const openLocationDialog = () => {
    setLocationVehicleID(selectedID || vehicles[0]?.id || '')
    setLatitude('')
    setLongitude('')
    setLocationTimestamp(toLocalDateTimeValue(new Date().toISOString()))
    setLocationError('')
    setLocationDialogOpen(true)
  }

  const submitLocation = async () => {
    const lat = Number(latitude)
    const lng = Number(longitude)
    if (!locationVehicleID || latitude.trim() === '' || longitude.trim() === '') {
      setLocationError('Select a vehicle and enter both coordinates.')
      return
    }
    if (!Number.isFinite(lat) || lat < -90 || lat > 90) {
      setLocationError('Latitude must be between -90 and 90.')
      return
    }
    if (!Number.isFinite(lng) || lng < -180 || lng > 180) {
      setLocationError('Longitude must be between -180 and 180.')
      return
    }
    const timestamp = new Date(locationTimestamp)
    if (!locationTimestamp || !Number.isFinite(timestamp.getTime())) {
      setLocationError('Enter a valid date and time.')
      return
    }
    setLocationSaving(true)
    setLocationError('')
    try {
      await api.updateVehicleLocation({
        vehicle_id: locationVehicleID,
        latitude: lat,
        longitude: lng,
        timestamp: timestamp.toISOString(),
      })
      setSelectedID(locationVehicleID)
      setLocationSuccess('Vehicle location updated.')
      setLocationDialogOpen(false)
      await refreshLocations(vehicles)
    } catch (reason) {
      setLocationError(getErrorMessage(reason))
    } finally {
      setLocationSaving(false)
    }
  }

  if (loading) return <LoadingState label="Loading live fleet map" />
  return (
    <Box className="page-stack">
      <PageHeader
        eyebrow="LIVE OPERATIONS"
        title="Vehicle tracking"
        description="Latest known vehicle positions and geofence boundaries. Positions refresh every 15 seconds."
        action={
          <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
            <Chip size="small" icon={<RefreshOutlined />} label={refreshing ? 'Refreshing' : `Updated ${lastRefresh ? lastRefresh.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '—'}`} variant="outlined" />
            <Button size="small" variant="contained" startIcon={<AddLocationOutlined />} onClick={openLocationDialog} disabled={vehicles.length === 0}>
              Report location
            </Button>
          </Stack>
        }
      />
      {error && <ErrorState message={error} onRetry={() => void loadBase()} />}
      <Card className="tracking-card">
        <Box className="tracking-layout">
          <Box className="tracking-map">
            {vehicles.length === 0 ? (
              <Box className="map-empty"><EmptyState title={error ? 'Vehicle data unavailable' : 'No vehicles registered'} description={error ? 'Connect to the backend to load vehicles.' : 'Add vehicles in the registry to see them on the map.'} /></Box>
            ) : (
              <MapView
                geofences={geofences}
                vehicles={mappedVehicles}
                selectedVehicleID={selectedID}
                onVehicleSelect={(item) => setSelectedID(item.vehicle.vehicle_id)}
                height={590}
              />
            )}
          </Box>
          <Box className="tracking-panel">
            <Box className="tracking-panel-head">
              <Typography variant="h3">Fleet positions</Typography>
              <Chip size="small" label={`${mappedVehicles.length} located`} variant="outlined" />
            </Box>
            <TextField
              label="Search vehicle or driver"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              fullWidth
              size="small"
            />
            <Box className="vehicle-scroll-list">
              {filteredVehicles.length === 0 ? <EmptyState title="No matching vehicles" description="Try a different search term." /> : filteredVehicles.map((vehicle) => {
                const position = locations.find((item) => item.vehicle_id === vehicle.id)
                return (
                  <button
                    type="button"
                    key={vehicle.id}
                    className={`vehicle-position-item ${selectedID === vehicle.id ? 'selected' : ''}`}
                    onClick={() => setSelectedID(vehicle.id)}
                  >
                    <Box className="vehicle-position-top">
                      <Typography variant="body2" sx={{ fontWeight: 650 }}>{vehicle.vehicle_number}</Typography>
                      <Box className="map-status-pip" />
                    </Box>
                    <Typography variant="caption" color="text.secondary">{vehicle.driver_name || 'Driver not provided'}</Typography>
                    <Typography variant="caption" className="position-detail">
                      {position?.current_location
                        ? `${position.current_location.latitude.toFixed(5)}, ${position.current_location.longitude.toFixed(5)}`
                        : 'No location received'}
                    </Typography>
                  </button>
                )
              })}
            </Box>
            <Divider />
            {selected ? (
              <Box className="selected-vehicle-details">
                <Typography className="eyebrow">SELECTED VEHICLE</Typography>
                <Typography variant="h3">{selected.vehicle_number}</Typography>
                <Typography variant="body2" color="text.secondary">{vehicles.find((item) => item.id === selectedID)?.driver_name}</Typography>
                <Stack direction="row" spacing={1} useFlexGap sx={{ flexWrap: 'wrap' }} className="geofence-chip-list">
                  {selected.current_geofences.length ? selected.current_geofences.map((item) => (
                    <Chip key={item.geofence_id} size="small" label={item.geofence_name} />
                  )) : <Chip size="small" variant="outlined" label="Outside geofences" />}
                </Stack>
                {selected.current_location && (
                  <Typography variant="caption" color="text.secondary">
                    Last reported {new Date(selected.current_location.timestamp).toLocaleString()}
                  </Typography>
                )}
              </Box>
            ) : (
              <Alert severity="info" variant="outlined">
                {error
                  ? 'Vehicle location data is unavailable. Retry the API request.'
                  : vehicles.length > 0 && !mappedVehicles.length
                    ? 'No vehicle locations have been reported yet.'
                  : 'Select a vehicle to view its latest known location.'}
              </Alert>
            )}
          </Box>
        </Box>
      </Card>
      <Typography variant="caption" color="text.secondary">
        Map positions are fetched from the location endpoint; alert messages do not modify vehicle positions.
      </Typography>
      {locationSuccess && <Alert severity="success" onClose={() => setLocationSuccess('')}>{locationSuccess}</Alert>}
      <Dialog open={locationDialogOpen} onClose={() => setLocationDialogOpen(false)} fullWidth maxWidth="sm">
        <DialogTitle>Report vehicle location</DialogTitle>
        <DialogContent>
          <Stack spacing={2} className="location-form">
            <TextField
              select
              label="Vehicle"
              value={locationVehicleID}
              onChange={(event) => setLocationVehicleID(event.target.value)}
              required
            >
              {vehicles.map((vehicle) => (
                <MenuItem key={vehicle.id} value={vehicle.id}>{vehicle.vehicle_number} · {vehicle.driver_name}</MenuItem>
              ))}
            </TextField>
            <Stack direction="row" spacing={1.5}>
              <TextField
                label="Latitude"
                type="number"
                slotProps={{ htmlInput: { step: 'any', min: -90, max: 90 } }}
                value={latitude}
                onChange={(event) => setLatitude(event.target.value)}
                required
                fullWidth
              />
              <TextField
                label="Longitude"
                type="number"
                slotProps={{ htmlInput: { step: 'any', min: -180, max: 180 } }}
                value={longitude}
                onChange={(event) => setLongitude(event.target.value)}
                required
                fullWidth
              />
            </Stack>
            <TextField
              label="Recorded at"
              type="datetime-local"
              slotProps={{ inputLabel: { shrink: true } }}
              value={locationTimestamp}
              onChange={(event) => setLocationTimestamp(event.target.value)}
              required
            />
            <Typography variant="caption" color="text.secondary">
              Coordinates are latitude then longitude. A membership transition may create violations and matching alerts.
            </Typography>
            {locationError && <Alert severity="error">{locationError}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLocationDialogOpen(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => void submitLocation()} disabled={locationSaving || vehicles.length === 0}>
            {locationSaving ? 'Submitting…' : 'Update location'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

function toLocalDateTimeValue(isoTimestamp: string) {
  const date = new Date(isoTimestamp)
  if (!Number.isFinite(date.getTime())) return ''
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
  return local.toISOString().slice(0, 16)
}
