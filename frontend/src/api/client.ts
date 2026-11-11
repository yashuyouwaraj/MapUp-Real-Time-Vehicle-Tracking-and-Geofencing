import axios from 'axios'
import type {
  AlertRulesResponse,
  ConfigureAlertRequest,
  ConfigureAlertResponse,
  CreateGeofenceRequest,
  CreateGeofenceResponse,
  CreateVehicleRequest,
  CreateVehicleResponse,
  GeofenceListResponse,
  TimedResponse,
  UpdateVehicleLocationRequest,
  UpdateVehicleLocationResponse,
  VehicleListResponse,
  VehicleLocationResponse,
  ViolationHistoryResponse,
} from '../types/api'

export const apiBaseURL = (import.meta.env.VITE_API_BASE_URL ?? '/api').replace(/\/$/, '')

export const apiClient = axios.create({
  baseURL: apiBaseURL,
  timeout: 12_000,
  headers: { 'Content-Type': 'application/json' },
})

export function getErrorMessage(error: unknown): string {
  if (axios.isAxiosError(error)) {
    const message = (error.response?.data as { message?: unknown } | undefined)?.message
    if (typeof message === 'string') return message
    if (!error.response) return 'Cannot reach the MapUp API. Check the backend connection.'
    return `Request failed (${error.response.status}).`
  }
  return error instanceof Error ? error.message : 'An unexpected error occurred.'
}

export const api = {
  health: () => apiClient.get<TimedResponse & { status: string; message: string }>('/health').then(({ data }) => data),
  geofences: (category?: string) =>
    apiClient.get<GeofenceListResponse>('/geofences', { params: category ? { category } : undefined }).then(({ data }) => data),
  createGeofence: (input: CreateGeofenceRequest) =>
    apiClient.post<CreateGeofenceResponse>('/geofences', input).then(({ data }) => data),
  vehicles: () => apiClient.get<VehicleListResponse>('/vehicles').then(({ data }) => data),
  createVehicle: (input: CreateVehicleRequest) =>
    apiClient.post<CreateVehicleResponse>('/vehicles', input).then(({ data }) => data),
  vehicleLocation: (vehicleID: string) =>
    apiClient.get<VehicleLocationResponse>(`/vehicles/location/${encodeURIComponent(vehicleID)}`).then(({ data }) => data),
  updateVehicleLocation: (input: UpdateVehicleLocationRequest) =>
    apiClient.post<UpdateVehicleLocationResponse>('/vehicles/location', input).then(({ data }) => data),
  alertRules: () => apiClient.get<AlertRulesResponse>('/alerts').then(({ data }) => data),
  configureAlert: (input: ConfigureAlertRequest) =>
    apiClient.post<ConfigureAlertResponse>('/alerts/configure', input).then(({ data }) => data),
  violations: (params: {
    vehicle_id?: string
    geofence_id?: string
    start_date?: string
    end_date?: string
    limit?: number
  }) => apiClient.get<ViolationHistoryResponse>('/violations/history', { params }).then(({ data }) => data),
}

export function websocketURL(): string {
  const configured = import.meta.env.VITE_API_BASE_URL
  const target = new URL(
    configured && /^https?:\/\//i.test(configured) ? configured : window.location.origin,
    window.location.origin,
  )
  target.protocol = target.protocol === 'https:' ? 'wss:' : 'ws:'
  target.pathname = '/ws/alerts'
  target.search = ''
  return target.toString()
}
