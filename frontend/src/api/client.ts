import axios from 'axios'
import type {
  AlertRulesResponse,
  AlertHistoryResponse,
  ConfigureAlertRequest,
  ConfigureAlertResponse,
  CreateGeofenceRequest,
  CreateGeofenceResponse,
  CreateVehicleRequest,
  CreateVehicleResponse,
  GeofenceListResponse,
  RegisterAccountRequest,
  TimedResponse,
  UpdateVehicleLocationRequest,
  UpdateVehicleLocationResponse,
  UpdateVehicleStatusResponse,
  UpdateAlertStatusResponse,
  VehicleListResponse,
  VehicleLocationResponse,
  ViolationHistoryResponse,
  WebSocketTicketResponse,
} from '../types/api'

const maximumGetRetries = 2
const retryableStatuses = new Set([408, 500, 502, 503, 504])
const inFlightGetRequests = new Map<string, Promise<unknown>>()

export const apiBaseURL = (import.meta.env.VITE_API_BASE_URL ?? '/api').replace(/\/$/, '')

export const apiClient = axios.create({
  baseURL: apiBaseURL,
  timeout: 12_000,
  withCredentials: true,
  headers: { 'Content-Type': 'application/json' },
})

apiClient.interceptors.response.use(undefined, (error: unknown) => {
  if (
    axios.isAxiosError(error) &&
    error.response?.status === 401 &&
    !error.config?.url?.startsWith('/auth/')
  ) {
    window.dispatchEvent(new Event('mapup:unauthorized'))
  }
  return Promise.reject(error)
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

function getWithRetry<T>(path: string, config?: Parameters<typeof apiClient.get>[1]): Promise<T> {
  return getOnce(path, config, () => {
    const request = (attempt: number): Promise<T> =>
      apiClient.get<T>(path, config).then(({ data }) => data).catch(async (error: unknown) => {
        if (attempt >= maximumGetRetries || !isRetryableGetError(error)) throw error
        await new Promise((resolve) => window.setTimeout(resolve, 500 * 2 ** attempt))
        return request(attempt + 1)
      })
    return request(0)
  })
}

function getOnce<T>(
  path: string,
  config: Parameters<typeof apiClient.get>[1],
  execute: () => Promise<T>,
): Promise<T> {
  const key = `${path}?${JSON.stringify(config?.params ?? {})}`
  const existing = inFlightGetRequests.get(key)
  if (existing) return existing as Promise<T>

  const request = execute()
  inFlightGetRequests.set(key, request)
  const clear = () => {
    if (inFlightGetRequests.get(key) === request) inFlightGetRequests.delete(key)
  }
  void request.then(clear, clear)
  return request
}

function isRetryableGetError(error: unknown): boolean {
  if (!axios.isAxiosError(error)) return false
  return error.response ? retryableStatuses.has(error.response.status) : true
}

export const api = {
  session: () => getOnce('/auth/session', undefined, () =>
    apiClient.get<{ authenticated: boolean; time_ns: string }>('/auth/session').then(({ data }) => data)),
  login: (username: string, password: string) =>
    apiClient.post<{ status: string; time_ns: string }>('/auth/login', { username, password })
      .then(({ data }) => data),
  register: (input: RegisterAccountRequest) =>
    apiClient.post<{ status: string; time_ns: string }>('/auth/register', input).then(({ data }) => data),
  logout: () =>
    apiClient.post<{ status: string; time_ns: string }>('/auth/logout').then(({ data }) => data),
  websocketTicket: (publicKey: string) =>
    apiClient.post<WebSocketTicketResponse>('/auth/ws-ticket', { public_key: publicKey })
      .then(({ data }) => data),
  health: () => getOnce('/health', undefined, () =>
    apiClient.get<TimedResponse & { status: string; message: string }>('/health').then(({ data }) => data)),
  readiness: () => getOnce('/ready', undefined, () =>
    apiClient.get<TimedResponse & { status: string; message: string }>('/ready').then(({ data }) => data)),
  geofences: (category?: string) =>
    getWithRetry<GeofenceListResponse>('/geofences', { params: category ? { category } : undefined }),
  createGeofence: (input: CreateGeofenceRequest) =>
    apiClient.post<CreateGeofenceResponse>('/geofences', input).then(({ data }) => data),
  vehicles: () => getWithRetry<VehicleListResponse>('/vehicles'),
  createVehicle: (input: CreateVehicleRequest) =>
    apiClient.post<CreateVehicleResponse>('/vehicles', input).then(({ data }) => data),
  updateVehicleStatus: (vehicleID: string, status: 'active' | 'inactive') =>
    apiClient.patch<UpdateVehicleStatusResponse>(`/vehicles/${encodeURIComponent(vehicleID)}/status`, { status })
      .then(({ data }) => data),
  vehicleLocation: (vehicleID: string) =>
    getWithRetry<VehicleLocationResponse>(`/vehicles/location/${encodeURIComponent(vehicleID)}`),
  updateVehicleLocation: (input: UpdateVehicleLocationRequest) =>
    apiClient.post<UpdateVehicleLocationResponse>('/vehicles/location', input).then(({ data }) => data),
  alertRules: (params?: { geofence_id?: string; vehicle_id?: string; event_type?: string }) =>
    getWithRetry<AlertRulesResponse>('/alerts', { params }),
  configureAlert: (input: ConfigureAlertRequest) =>
    apiClient.post<ConfigureAlertResponse>('/alerts/configure', input).then(({ data }) => data),
  updateAlertStatus: (alertID: string, status: 'active' | 'inactive') =>
    apiClient.patch<UpdateAlertStatusResponse>(`/alerts/${encodeURIComponent(alertID)}/status`, { status })
      .then(({ data }) => data),
  alertHistory: (params: {
    vehicle_id?: string
    geofence_id?: string
    event_type?: 'entry' | 'exit'
    start_date?: string
    end_date?: string
    page?: number
    limit?: number
  }) => getWithRetry<AlertHistoryResponse>('/alerts/history', { params }),
  violations: (params: {
    vehicle_id?: string
    geofence_id?: string
    start_date?: string
    end_date?: string
    page?: number
    limit?: number
  }) => getWithRetry<ViolationHistoryResponse>('/violations/history', { params }),
}

export function websocketURL(): string {
  const configuredWebSocketURL = import.meta.env.VITE_WEBSOCKET_URL
  if (configuredWebSocketURL) return new URL(configuredWebSocketURL, window.location.origin).toString()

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
