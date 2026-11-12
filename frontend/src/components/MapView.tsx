import { useEffect, useMemo, useRef, useState } from 'react'
import L from 'leaflet'
import { MapContainer, Marker, Polygon, Popup, TileLayer, useMap, useMapEvents } from 'react-leaflet'
import { useTheme } from '@mui/material'
import type { Coordinate, Geofence, Vehicle } from '../types/api'
import {
  clusterProjectedItems,
  createVehicleClusterIcon,
  createVehicleMarkerIcon,
  createVehicleShortIDs,
  vehicleColorForID,
} from './vehicleMarker'

export interface MappedVehicle {
  vehicle: Vehicle
  location: NonNullable<Vehicle['current_location']>
}

const locationSelectionIcon = new L.DivIcon({
  className: 'location-selection-marker',
  html: '<span class="location-selection-marker-dot"></span>',
  iconSize: [24, 24],
  iconAnchor: [12, 12],
})

export function MapView({
  geofences = [],
  vehicles = [],
  selectedVehicleID,
  centerVehicleRequest = 0,
  onVehicleSelect,
  onGeofenceSelect,
  onMapClick,
  selectionMarker,
  drawPoints,
  center,
  height = 520,
  zoomAnimation = true,
}: {
  geofences?: Geofence[]
  vehicles?: MappedVehicle[]
  selectedVehicleID?: string
  centerVehicleRequest?: number
  onVehicleSelect?: (vehicle: MappedVehicle) => void
  onGeofenceSelect?: (geofence: Geofence) => void
  onMapClick?: (coordinate: Coordinate) => void
  selectionMarker?: Coordinate | null
  drawPoints?: Coordinate[]
  center?: [number, number]
  height?: number
  zoomAnimation?: boolean
}) {
  const theme = useTheme()
  const categoryColors: Record<string, string> = {
    delivery_zone: theme.palette.primary.main,
    restricted_zone: theme.palette.error.main,
    toll_zone: theme.palette.secondary.main,
    customer_area: theme.palette.info.main,
  }
  const actualCenter = center ?? getDefaultCenter(geofences, vehicles)
  const hasMapCoordinates = geofences.some((geofence) => geofence.coordinates.some(isValidCoordinate)) ||
    vehicles.some(({ location }) => isValidCoordinate([location.latitude, location.longitude]))
  const safeDrawPoints = drawPoints?.filter(isValidCoordinate)
  return (
    <div className="map-frame" style={{ height }}>
      <MapContainer
        center={actualCenter}
        zoom={hasMapCoordinates ? 11 : 2}
        scrollWheelZoom
        zoomAnimation={zoomAnimation}
        className="leaflet-map"
      >
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
        />
        <FitMap geofences={geofences} vehicles={vehicles} />
        <VehicleSelectionController
          vehicles={vehicles}
          selectedVehicleID={selectedVehicleID}
          centerVehicleRequest={centerVehicleRequest}
        />
        {onMapClick && <MapClickHandler onClick={onMapClick} />}
        {geofences.map((geofence) => {
          const color = categoryColors[geofence.category] ?? theme.palette.primary.main
          return (
            <Polygon
              key={geofence.id}
              positions={geofence.coordinates}
              pathOptions={{
                color,
                fillColor: color,
                fillOpacity: 0.13,
                weight: 2,
                bubblingMouseEvents: !onMapClick,
              }}
              eventHandlers={{
                click: (event) => {
                  if (onMapClick) onMapClick([event.latlng.lat, event.latlng.lng])
                  onGeofenceSelect?.(geofence)
                },
              }}
            >
              <Popup>
                <strong>{geofence.name}</strong><br />
                {geofence.category.replaceAll('_', ' ')}
              </Popup>
            </Polygon>
          )
        })}
        <VehicleLayer
          vehicles={vehicles}
          selectedVehicleID={selectedVehicleID}
          onVehicleSelect={onVehicleSelect}
        />
        {selectionMarker && isValidCoordinate(selectionMarker) && (
          <Marker position={selectionMarker} icon={locationSelectionIcon} />
        )}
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

function VehicleSelectionController({
  vehicles,
  selectedVehicleID,
  centerVehicleRequest,
}: {
  vehicles: MappedVehicle[]
  selectedVehicleID?: string
  centerVehicleRequest: number
}) {
  const map = useMap()
  const lastCenteredSelection = useRef<{ id: string; request: number } | null>(null)
  useEffect(() => {
    if (!selectedVehicleID) return
    const previous = lastCenteredSelection.current
    if (previous?.id === selectedVehicleID && previous.request === centerVehicleRequest) return
    const selected = vehicles.find(({ vehicle }) => vehicle.id === selectedVehicleID)
    if (!selected) return
    lastCenteredSelection.current = { id: selectedVehicleID, request: centerVehicleRequest }
    map.flyTo(
      [selected.location.latitude, selected.location.longitude],
      Math.max(map.getZoom(), 15),
      { animate: true, duration: 0.45 },
    )
  }, [centerVehicleRequest, map, selectedVehicleID, vehicles])
  return null
}

interface ProjectedVehicle {
  mapped: MappedVehicle
  point: L.Point
}

function VehicleLayer({
  vehicles,
  selectedVehicleID,
  onVehicleSelect,
}: {
  vehicles: MappedVehicle[]
  selectedVehicleID?: string
  onVehicleSelect?: (vehicle: MappedVehicle) => void
}) {
  const map = useMap()
  const [zoom, setZoom] = useState(() => map.getZoom())
  useMapEvents({
    zoomend: () => setZoom(map.getZoom()),
  })
  const projectedVehicles = useMemo<ProjectedVehicle[]>(() => vehicles.flatMap((mapped) => {
    const coordinate: Coordinate = [mapped.location.latitude, mapped.location.longitude]
    return isValidCoordinate(coordinate)
      ? [{ mapped, point: map.project(coordinate, zoom) }]
      : []
  }), [map, vehicles, zoom])
  const groups = useMemo(
    () => clusterProjectedItems(projectedVehicles, 44),
    [projectedVehicles],
  )
  const shortIDs = useMemo(
    () => createVehicleShortIDs(vehicles.map(({ vehicle }) => vehicle.id)),
    [vehicles],
  )

  return (
    <>
      {groups.map((group) => {
        const groupIDs = group.map(({ mapped }) => mapped.vehicle.id)
        if (group.length > 1 && !groupIDs.includes(selectedVehicleID ?? '')) {
          const x = group.reduce((sum, item) => sum + item.point.x, 0) / group.length
          const y = group.reduce((sum, item) => sum + item.point.y, 0) / group.length
          const position = map.unproject(L.point(x, y), zoom)
          const bounds = L.latLngBounds(group.map(({ mapped }) => [
            mapped.location.latitude,
            mapped.location.longitude,
          ]))
          const clusterKey = [...groupIDs].sort().join('|')
          return (
            <Marker
              key={`cluster-${clusterKey}`}
              position={position}
              icon={createVehicleClusterIcon(group.length)}
              title={`${group.length} vehicles clustered; activate to zoom in`}
              eventHandlers={{
                click: () => {
                  if (bounds.getSouthWest().equals(bounds.getNorthEast())) {
                    map.setView(bounds.getCenter(), Math.min(map.getZoom() + 2, 18))
                  } else {
                    map.fitBounds(bounds, {
                      padding: [40, 40],
                      maxZoom: Math.min(map.getZoom() + 4, 18),
                    })
                  }
                },
              }}
            >
              <Popup>
                <strong>{group.length} nearby vehicles</strong>
                <div className="vehicle-cluster-popup-list">
                  {group.map(({ mapped }) => (
                    <div className="vehicle-cluster-popup-item" key={mapped.vehicle.id}>
                      <span
                        className="vehicle-cluster-popup-swatch"
                        aria-hidden="true"
                        style={{ backgroundColor: vehicleColorForID(mapped.vehicle.id) }}
                      />
                      <button
                        type="button"
                        onClick={() => onVehicleSelect?.(mapped)}
                      >
                        {mapped.vehicle.vehicle_number}
                      </button>
                      <span>{mapped.vehicle.id}</span>
                    </div>
                  ))}
                </div>
              </Popup>
            </Marker>
          )
        }

        return group.map(({ mapped }) => (
          <VehicleMarker
            key={mapped.vehicle.id}
            mapped={mapped}
            label={shortIDs.get(mapped.vehicle.id) ?? mapped.vehicle.id}
            selected={selectedVehicleID === mapped.vehicle.id}
            showLabel={zoom >= 17}
            onSelect={onVehicleSelect}
          />
        ))
      })}
    </>
  )
}

function VehicleMarker({
  mapped,
  label,
  selected,
  showLabel,
  onSelect,
}: {
  mapped: MappedVehicle
  label: string
  selected: boolean
  showLabel: boolean
  onSelect?: (vehicle: MappedVehicle) => void
}) {
  const { vehicle, location } = mapped
  const position = useMemo<Coordinate>(
    () => [location.latitude, location.longitude],
    [location.latitude, location.longitude],
  )
  const eventHandlers = useMemo(() => ({
    click: () => onSelect?.(mapped),
  }), [mapped, onSelect])
  const icon = useMemo(() => createVehicleMarkerIcon({
    color: vehicleColorForID(vehicle.id),
    label,
    selected,
    status: vehicle.status,
    showLabel,
  }), [label, selected, showLabel, vehicle.id, vehicle.status])
  const title = `Vehicle ${vehicle.id} (${vehicle.vehicle_number})`
  return (
    <Marker
      position={position}
      icon={icon}
      title={title}
      zIndexOffset={selected ? 1000 : 0}
      eventHandlers={eventHandlers}
    >
      <Popup>
        <strong>Vehicle ID:</strong> {vehicle.id}<br />
        <strong>Vehicle:</strong> {vehicle.vehicle_number}<br />
        <strong>Status:</strong> {vehicle.status}<br />
        <strong>Last updated:</strong> {new Date(location.timestamp).toLocaleString()}
        <br />
        <strong>Geofences:</strong> {vehicle.current_geofences.map((item) => item.geofence_name).join(', ') || 'Outside active geofences'}
      </Popup>
    </Marker>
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
    const points: Coordinate[] = [
      ...geofences.flatMap((geofence) => geofence.coordinates),
      ...vehicles.map(({ location }) => [location.latitude, location.longitude] as [number, number]),
    ].filter(isValidCoordinate)
    if (points.length > 0) {
      const bounds = L.latLngBounds(points)
      const southWest = bounds.getSouthWest()
      const northEast = bounds.getNorthEast()
      if (southWest.equals(northEast)) {
        map.setView(bounds.getCenter(), 15, { animate: false })
      } else {
        map.fitBounds(bounds, { padding: [36, 36], maxZoom: 15, animate: false })
      }
      fitted.current = true
    }
  }, [map, geofences, vehicles])
  return null
}

function getDefaultCenter(geofences: Geofence[], vehicles: MappedVehicle[]): [number, number] {
  const firstVehicle = vehicles.find(({ location }) =>
    isValidCoordinate([location.latitude, location.longitude]),
  )?.location
  if (firstVehicle) return [firstVehicle.latitude, firstVehicle.longitude]
  const firstPoint = geofences.flatMap((geofence) => geofence.coordinates).find(isValidCoordinate)
  if (firstPoint) return firstPoint
  return [20, 0]
}

function isValidCoordinate([latitude, longitude]: Coordinate) {
  return Number.isFinite(latitude) &&
    latitude >= -90 &&
    latitude <= 90 &&
    Number.isFinite(longitude) &&
    longitude >= -180 &&
    longitude <= 180
}
