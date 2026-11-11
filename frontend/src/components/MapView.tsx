import { useEffect, useRef } from 'react'
import L from 'leaflet'
import { MapContainer, Marker, Polygon, Popup, TileLayer, useMap, useMapEvents } from 'react-leaflet'
import { useTheme } from '@mui/material'
import type { Coordinate, Geofence, VehicleLocationResponse } from '../types/api'

export interface MappedVehicle {
  vehicle: VehicleLocationResponse
  location: NonNullable<VehicleLocationResponse['current_location']>
}

const vehicleIcon = new L.DivIcon({
  className: 'vehicle-marker',
  html: '<span class="vehicle-marker-dot"></span>',
  iconSize: [20, 20],
  iconAnchor: [10, 10],
})
const selectedVehicleIcon = new L.DivIcon({
  className: 'vehicle-marker selected',
  html: '<span class="vehicle-marker-dot"></span>',
  iconSize: [24, 24],
  iconAnchor: [12, 12],
})

export function MapView({
  geofences = [],
  vehicles = [],
  selectedVehicleID,
  onVehicleSelect,
  onMapClick,
  drawPoints,
  center,
  height = 520,
}: {
  geofences?: Geofence[]
  vehicles?: MappedVehicle[]
  selectedVehicleID?: string
  onVehicleSelect?: (vehicle: MappedVehicle) => void
  onMapClick?: (coordinate: Coordinate) => void
  drawPoints?: Coordinate[]
  center?: [number, number]
  height?: number
}) {
  const theme = useTheme()
  const categoryColors: Record<string, string> = {
    delivery_zone: theme.palette.primary.main,
    restricted_zone: theme.palette.error.main,
    toll_zone: theme.palette.secondary.main,
    customer_area: theme.palette.info.main,
  }
  const actualCenter = center ?? getDefaultCenter(geofences, vehicles)
  const safeDrawPoints = drawPoints?.filter(([latitude, longitude]) => Number.isFinite(latitude) && Number.isFinite(longitude))
  return (
    <div className="map-frame" style={{ height }}>
      <MapContainer center={actualCenter} zoom={vehicles.length || geofences.length ? 11 : 2} scrollWheelZoom className="leaflet-map">
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
        />
        <FitMap geofences={geofences} vehicles={vehicles} />
        {onMapClick && <MapClickHandler onClick={onMapClick} />}
        {geofences.map((geofence) => {
          const color = categoryColors[geofence.category] ?? theme.palette.primary.main
          return (
            <Polygon
              key={geofence.id}
              positions={geofence.coordinates}
              pathOptions={{ color, fillColor: color, fillOpacity: 0.13, weight: 2 }}
            >
              <Popup>
                <strong>{geofence.name}</strong><br />
                {geofence.category.replaceAll('_', ' ')}
              </Popup>
            </Polygon>
          )
        })}
        {vehicles.map((mapped) => (
          <Marker
            key={mapped.vehicle.vehicle_id}
            position={[mapped.location.latitude, mapped.location.longitude]}
            icon={selectedVehicleID === mapped.vehicle.vehicle_id ? selectedVehicleIcon : vehicleIcon}
            eventHandlers={{ click: () => onVehicleSelect?.(mapped) }}
          >
            <Popup>
              <strong>{mapped.vehicle.vehicle_number}</strong><br />
              {mapped.vehicle.current_geofences.map((item) => item.geofence_name).join(', ') || 'Outside active geofences'}
              <br />Updated {new Date(mapped.location.timestamp).toLocaleString()}
            </Popup>
          </Marker>
        ))}
        {safeDrawPoints && safeDrawPoints.length > 0 && (
          <>
            {safeDrawPoints.map((point, index) => (
              <Marker
                key={`${point[0]}-${point[1]}-${index}`}
                position={point}
                icon={new L.DivIcon({
                  className: 'draw-marker',
                  html: `<span>${index + 1}</span>`,
                  iconSize: [24, 24],
                  iconAnchor: [12, 12],
                })}
              />
            ))}
            {safeDrawPoints.length > 1 && (
              <Polygon
                positions={safeDrawPoints}
                pathOptions={{ color: theme.palette.secondary.main, fillOpacity: 0.08, dashArray: '5 6' }}
              />
            )}
          </>
        )}
      </MapContainer>
    </div>
  )
}

function MapClickHandler({ onClick }: { onClick: (coordinate: Coordinate) => void }) {
  useMapEvents({ click: (event) => onClick([event.latlng.lat, event.latlng.lng]) })
  return null
}

function FitMap({
  geofences,
  vehicles,
}: {
  geofences: Geofence[]
  vehicles: MappedVehicle[]
}) {
  const map = useMap()
  const fitted = useRef(false)
  useEffect(() => {
    if (fitted.current || (geofences.length === 0 && vehicles.length === 0)) return
    const points: L.LatLngExpression[] = [
      ...geofences.flatMap((geofence) => geofence.coordinates),
      ...vehicles.map(({ location }) => [location.latitude, location.longitude] as [number, number]),
    ]
    if (points.length > 0) {
      map.fitBounds(L.latLngBounds(points), { padding: [36, 36], maxZoom: 13 })
      fitted.current = true
    }
  }, [map, geofences, vehicles])
  return null
}

function getDefaultCenter(geofences: Geofence[], vehicles: MappedVehicle[]): [number, number] {
  const firstVehicle = vehicles[0]?.location
  if (firstVehicle) return [firstVehicle.latitude, firstVehicle.longitude]
  const firstPoint = geofences[0]?.coordinates[0]
  if (firstPoint) return firstPoint
  return [20, 0]
}
