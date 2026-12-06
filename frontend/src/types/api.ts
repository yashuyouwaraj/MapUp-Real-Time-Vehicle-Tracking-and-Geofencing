export type Coordinate = [latitude: number, longitude: number]

export interface TimedResponse {
  time_ns: string
}

export interface WebSocketTicketResponse extends TimedResponse {
  ticket: string
  challenge: string
  expires_in: number
}

export interface ApiErrorResponse extends TimedResponse {
  message: string
}

export interface RegisterAccountRequest {
  username: string
  email: string
  password: string
  confirm_password: string
}

export interface Geofence {
  id: string
  name: string
  description: string
  coordinates: Coordinate[]
  category: 'delivery_zone' | 'restricted_zone' | 'toll_zone' | 'customer_area'
  created_at: string
}

export interface GeofenceListResponse extends TimedResponse {
  geofences: Geofence[]
}

export interface CreateGeofenceRequest {
  name: string
  description: string
  coordinates: Coordinate[]
  category: Geofence['category']
}

export interface CreateGeofenceResponse extends TimedResponse {
  id: string
  name: string
  status: string
}

export interface Vehicle {
  id: string
  vehicle_number: string
  driver_name: string
  vehicle_type: string
  phone: string
  status: string
  created_at: string
  current_location: VehicleLocation | null
  current_geofences: CurrentGeofence[]
}

export interface VehicleListResponse extends TimedResponse {
  vehicles: Vehicle[]
}

export interface CreateVehicleRequest {
  vehicle_number: string
  driver_name: string
  vehicle_type: string
  phone: string
}

export interface CreateVehicleResponse extends TimedResponse {
  id: string
  vehicle_number: string
  status: string
}

export interface UpdateVehicleStatusResponse extends TimedResponse {
  id: string
  status: 'active' | 'inactive'
}

export interface VehicleLocation {
  latitude: number
  longitude: number
  timestamp: string
}

export interface CurrentGeofence {
  geofence_id: string
  geofence_name: string
  category: string
}

export interface VehicleLocationResponse extends TimedResponse {
  vehicle_id: string
  vehicle_number: string
  current_location: VehicleLocation | null
  current_geofences: CurrentGeofence[]
}

export interface UpdateVehicleLocationRequest {
  vehicle_id: string
  latitude: number
  longitude: number
  timestamp: string
}

export interface UpdatedLocationGeofence {
  geofence_id: string
  geofence_name: string
  status: string
}

export interface UpdateVehicleLocationResponse extends TimedResponse {
  vehicle_id: string
  location_updated: boolean
  current_geofences: UpdatedLocationGeofence[]
}

export interface ConfigureAlertRequest {
  geofence_id: string
  vehicle_id?: string
  event_type: 'entry' | 'exit' | 'both'
}

export interface ConfigureAlertResponse extends TimedResponse {
  alert_id: string
  geofence_id: string
  vehicle_id: string | null
  event_type: 'entry' | 'exit' | 'both'
  status: 'active' | 'inactive'
}

export interface AlertRule {
  alert_id: string
  geofence_id: string
  geofence_name: string
  vehicle_id: string | null
  vehicle_number: string | null
  event_type: 'entry' | 'exit' | 'both'
  status: 'active' | 'inactive'
  created_at: string
}

export interface AlertRulesResponse extends TimedResponse {
  alerts: AlertRule[]
}

export interface AlertHistoryEvent {
  event_id: string
  event_type: 'entry' | 'exit'
  timestamp: string
  vehicle: {
    vehicle_id: string
    vehicle_number: string
    driver_name: string
  }
  geofence: {
    geofence_id: string
    geofence_name: string
    category: string
  }
  location: {
    latitude: number
    longitude: number
  }
}

export interface AlertHistoryResponse extends TimedResponse {
  alerts: AlertHistoryEvent[]
  total_count: number
  page: number
  limit: number
  total_pages: number
  has_previous: boolean
  has_next: boolean
}

export interface UpdateAlertStatusResponse extends TimedResponse {
  alert_id: string
  status: 'active' | 'inactive'
}

export interface LiveAlert {
  event_id: string
  event_type: 'entry' | 'exit'
  timestamp: string
  vehicle: {
    vehicle_id: string
    vehicle_number: string
    driver_name: string
  }
  geofence: {
    geofence_id: string
    geofence_name: string
    category: string
  }
  location: {
    latitude: number
    longitude: number
  }
}

export interface Violation {
  id: string
  vehicle_id: string
  vehicle_number: string
  geofence_id: string
  geofence_name: string
  event_type: 'entry' | 'exit'
  latitude: number
  longitude: number
  timestamp: string
}

export interface ViolationHistoryResponse extends TimedResponse {
  violations: Violation[]
  total_count: number
  page: number
  limit: number
  total_pages: number
  has_previous: boolean
  has_next: boolean
}
