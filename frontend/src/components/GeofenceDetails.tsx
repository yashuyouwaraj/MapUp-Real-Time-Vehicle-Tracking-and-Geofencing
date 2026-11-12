import { Box, Stack, Typography } from '@mui/material'
import type { Geofence } from '../types/api'

export function GeofenceDetails({ geofence }: { geofence: Geofence }) {
  return (
    <Stack spacing={1.5} className="geofence-details">
      <Box>
        <Typography variant="caption" color="text.secondary">CATEGORY</Typography>
        <Typography>{geofence.category}</Typography>
      </Box>
      <Box>
        <Typography variant="caption" color="text.secondary">DESCRIPTION</Typography>
        <Typography>{geofence.description || '—'}</Typography>
      </Box>
      <Box>
        <Typography variant="subtitle2">Boundary coordinates ({geofence.coordinates.length})</Typography>
        <Box component="ol" sx={{ m: 0, pl: 2.5 }}>
          {geofence.coordinates.map(([latitude, longitude], index) => (
            <Typography component="li" variant="body2" className="tabular-number" key={`${index}-${latitude}-${longitude}`}>
              Latitude: {latitude.toFixed(6)}, Longitude: {longitude.toFixed(6)}
            </Typography>
          ))}
        </Box>
      </Box>
    </Stack>
  )
}
