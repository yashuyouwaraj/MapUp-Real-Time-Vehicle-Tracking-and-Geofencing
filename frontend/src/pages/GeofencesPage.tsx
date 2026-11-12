import { useCallback, useEffect, useRef, useState } from 'react'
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
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Snackbar,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material'
import AddOutlined from '@mui/icons-material/AddOutlined'
import DeleteOutlineOutlined from '@mui/icons-material/DeleteOutlineOutlined'
import MapOutlined from '@mui/icons-material/MapOutlined'
import { api, getErrorMessage } from '../api/client'
import { EmptyState, ErrorState, LoadingState } from '../components/Feedback'
import { MapView } from '../components/MapView'
import { PageHeader, PageAction } from '../components/PageHeader'
import { RecordId } from '../components/RecordId'
import { StatusLabel } from '../components/StatusLabel'
import { useApiRecovery } from '../hooks/useApiRecovery'
import { filterGeofencesByCategory, validatePolygon, type GeofenceCategoryFilter } from '../utils/geofence'
import type { Coordinate, Geofence, CreateGeofenceRequest } from '../types/api'

const categories: CreateGeofenceRequest['category'][] = ['delivery_zone', 'restricted_zone', 'toll_zone', 'customer_area']

export default function GeofencesPage() {
  const [geofences, setGeofences] = useState<Geofence[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [stale, setStale] = useState(false)
  const [hasLoadedData, setHasLoadedData] = useState(false)
  const hasLoaded = useRef(false)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [selected, setSelected] = useState<Geofence | null>(null)
  const [categoryFilter, setCategoryFilter] = useState<GeofenceCategoryFilter>('all')
  const [toast, setToast] = useState('')
  const [saving, setSaving] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [category, setCategory] = useState<CreateGeofenceRequest['category']>('delivery_zone')
  const [points, setPoints] = useState<Coordinate[]>([])
  const [formError, setFormError] = useState('')

  const load = useCallback(async () => {
    try {
      const response = await api.geofences()
      setError('')
      setGeofences(response.geofences ?? [])
      setStale(false)
      hasLoaded.current = true
      setHasLoadedData(true)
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
  const visibleGeofences = filterGeofencesByCategory(geofences, categoryFilter)

  useEffect(() => {
    if (selected && categoryFilter !== 'all' && selected.category !== categoryFilter) {
      setSelected(null)
    }
  }, [selected, categoryFilter])

  const resetForm = () => {
    setName('')
    setDescription('')
    setCategory('delivery_zone')
    setPoints([])
    setFormError('')
  }
  const closeForm = () => {
    setDialogOpen(false)
    resetForm()
  }
  const addPoint = (coordinate: Coordinate) => {
    setPoints((current) => {
      if (current.length > 2 && sameCoordinate(current[0], current[current.length - 1])) {
        return [...current.slice(0, -1), coordinate, current[0]]
      }
      return [...current, coordinate]
    })
  }
  const closePolygon = () => {
    if (points.length < 3) {
      setFormError('Add at least three vertices before closing the polygon.')
      return
    }
    setPoints((current) => sameCoordinate(current[0], current[current.length - 1]) ? current : [...current, current[0]])
    setFormError('')
  }
  const save = async () => {
    const polygonError = validatePolygon(points)
    if (!name.trim()) {
      setFormError('Geofence name is required.')
      return
    }
    if (polygonError) {
      setFormError(polygonError)
      return
    }
    setSaving(true)
    setFormError('')
    try {
      await api.createGeofence({ name: name.trim(), description: description.trim(), category, coordinates: points })
      setToast('Geofence created successfully.')
      closeForm()
      await load()
    } catch (reason) {
      setFormError(getErrorMessage(reason))
    } finally {
      setSaving(false)
    }
  }

  if (loading) return <LoadingState label="Loading geofences" />
  return (
    <Box className="page-stack">
      <PageHeader
        eyebrow="OPERATIONAL BOUNDARIES"
        title="Geofences"
        description="Manage monitored zones and review their boundaries."
        action={<PageAction startIcon={<AddOutlined />} onClick={() => setDialogOpen(true)}>Create geofence</PageAction>}
      />
      {displayError && <ErrorState message={displayError} stale={dataIsStale} onRetry={() => void load()} />}
      <Card>
        <CardContent>
          <Box className="card-heading">
            <Box>
              <Typography variant="h3">Configured geofences</Typography>
              <Typography variant="caption" color="text.secondary">{geofences.length} zones returned by the API</Typography>
            </Box>
            <FormControl size="small" sx={{ minWidth: 190 }}>
              <InputLabel id="geofence-list-category-label">Category</InputLabel>
              <Select
                labelId="geofence-list-category-label"
                label="Category"
                value={categoryFilter}
                onChange={(event) => setCategoryFilter(event.target.value as GeofenceCategoryFilter)}
              >
                <MenuItem value="all">All categories</MenuItem>
                {categories.map((item) => <MenuItem key={item} value={item}>{item.replaceAll('_', ' ')}</MenuItem>)}
              </Select>
            </FormControl>
          </Box>
          {visibleGeofences.length === 0 ? <EmptyState title={displayError ? 'Geofence data unavailable' : geofences.length ? 'No matching geofences' : 'No geofences yet'} description={displayError ? 'Connect to the backend to load configured zones.' : geofences.length ? 'Choose another category or select All categories.' : 'Create a geofence and draw its boundary on the map.'} /> : (
            <Table className="data-table geofence-registry-table">
              <TableHead><TableRow><TableCell>NAME</TableCell><TableCell>CATEGORY</TableCell><TableCell>DESCRIPTION</TableCell><TableCell>STATUS</TableCell><TableCell>CREATED</TableCell><TableCell /></TableRow></TableHead>
              <TableBody>{visibleGeofences.map((geofence) => (
                <TableRow key={geofence.id} hover>
                  <TableCell>
                    <Typography noWrap title={geofence.name} sx={{ fontWeight: 650 }}>{geofence.name}</Typography>
                    <RecordId value={geofence.id} />
                  </TableCell>
                  <TableCell><StatusLabel status={geofence.category.replaceAll('_', ' ')} /></TableCell>
                  <TableCell className="description-cell" title={geofence.description}>{geofence.description || '—'}</TableCell>
                  <TableCell><StatusLabel status="Active" /></TableCell>
                  <TableCell className="tabular-number">{new Date(geofence.created_at).toLocaleDateString()}</TableCell>
                  <TableCell><Button size="small" startIcon={<MapOutlined />} onClick={() => setSelected(geofence)}>View map</Button></TableCell>
                </TableRow>
              ))}</TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <Dialog open={dialogOpen} onClose={closeForm} fullWidth maxWidth="lg">
        <DialogTitle>Create geofence</DialogTitle>
        <DialogContent className="geofence-dialog-content">
          <Stack spacing={2} className="geofence-form-fields">
            <TextField label="Geofence name" value={name} onChange={(event) => setName(event.target.value)} required fullWidth />
            <TextField label="Description" value={description} onChange={(event) => setDescription(event.target.value)} multiline minRows={2} fullWidth />
            <FormControl fullWidth>
              <InputLabel id="geofence-category-label">Category</InputLabel>
              <Select labelId="geofence-category-label" label="Category" value={category} onChange={(event) => setCategory(event.target.value as CreateGeofenceRequest['category'])}>
                {categories.map((item) => <MenuItem key={item} value={item}>{item.replaceAll('_', ' ')}</MenuItem>)}
              </Select>
            </FormControl>
            <Alert severity="info" variant="outlined">
              Click the map to add points, then close the polygon. Coordinates are submitted as [latitude, longitude].
            </Alert>
            {formError && <Alert severity="error">{formError}</Alert>}
            <Stack direction="row" spacing={1} useFlexGap sx={{ flexWrap: 'wrap' }}>
              <Button variant="outlined" onClick={closePolygon} disabled={points.length < 3}>Close polygon</Button>
              <Button variant="text" color="error" onClick={() => setPoints([])} disabled={points.length === 0} startIcon={<DeleteOutlineOutlined />}>Clear points</Button>
            </Stack>
            <Box className="coordinate-editor">
              <Typography variant="subtitle2">Boundary coordinates ({points.length})</Typography>
              {points.length === 0 ? <Typography variant="caption" color="text.secondary">No points. Click the map to start.</Typography> : points.map(([latitude, longitude], index) => (
                <Stack key={`${latitude}-${longitude}-${index}`} direction="row" spacing={1} sx={{ alignItems: 'center' }}>
                  <Typography variant="caption" className="tabular-number coordinate-index">{String(index + 1).padStart(2, '0')}</Typography>
                  <TextField
                    label="Latitude"
                    type="number"
                    slotProps={{ htmlInput: { step: 'any', min: -90, max: 90 } }}
                    value={Number.isFinite(latitude) ? latitude : ''}
                    onChange={(event) => updatePoint(index, 0, event.target.value, setPoints)}
                  />
                  <TextField
                    label="Longitude"
                    type="number"
                    slotProps={{ htmlInput: { step: 'any', min: -180, max: 180 } }}
                    value={Number.isFinite(longitude) ? longitude : ''}
                    onChange={(event) => updatePoint(index, 1, event.target.value, setPoints)}
                  />
                  <Button aria-label={`Remove point ${index + 1}`} onClick={() => setPoints((current) => current.filter((_, itemIndex) => itemIndex !== index))} color="error" size="small">Remove</Button>
                </Stack>
              ))}
            </Box>
          </Stack>
          <Box className="geofence-draw-map">
            <MapView drawPoints={points} onMapClick={addPoint} height={540} zoomAnimation={false} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeForm}>Cancel</Button>
          <Button variant="contained" onClick={() => void save()} disabled={saving}>{saving ? 'Saving…' : 'Save geofence'}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={selected !== null} onClose={() => setSelected(null)} fullWidth maxWidth="md">
        <DialogTitle>{selected?.name}</DialogTitle>
        <DialogContent>
          {selected && (
            <Box className="page-stack">
              <Typography color="text.secondary">{selected.description || selected.category.replaceAll('_', ' ')}</Typography>
              <MapView geofences={[selected]} height={470} zoomAnimation={false} />
              <Typography variant="caption" color="text.secondary">{selected.coordinates.length} boundary coordinate pairs</Typography>
            </Box>
          )}
        </DialogContent>
        <DialogActions><Button onClick={() => setSelected(null)}>Close</Button></DialogActions>
      </Dialog>
      <Snackbar open={Boolean(toast)} autoHideDuration={5000} onClose={() => setToast('')} message={toast} />
    </Box>
  )
}

function sameCoordinate(left: Coordinate, right: Coordinate) {
  return left[0] === right[0] && left[1] === right[1]
}

function updatePoint(
  index: number,
  axis: 0 | 1,
  value: string,
  setPoints: React.Dispatch<React.SetStateAction<Coordinate[]>>,
) {
  const numeric = value === '' ? Number.NaN : Number(value)
  setPoints((current) => {
    const updated = current.map((point) => [...point] as Coordinate)
    updated[index][axis] = numeric
    if (index === 0 && current.length > 1 && sameCoordinate(current[0], current[current.length - 1])) {
      updated[updated.length - 1][axis] = numeric
    }
    return updated
  })
}
