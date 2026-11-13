// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AppDataProvider } from '../contexts/AppDataContext'
import VehiclesPage from './VehiclesPage'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('vehicle registry status', () => {
  it('updates and displays a vehicle status from the registry', async () => {
    vi.spyOn(api, 'vehicles').mockResolvedValue({
      vehicles: [{
        id: 'veh_1',
        vehicle_number: 'V-1',
        driver_name: 'Driver',
        vehicle_type: 'Truck',
        phone: '123',
        status: 'active',
        created_at: '2026-11-12T10:00:00Z',
        current_location: null,
        current_geofences: [],
      }],
      time_ns: '1',
    })
    const updateStatus = vi.spyOn(api, 'updateVehicleStatus').mockResolvedValue({
      id: 'veh_1',
      status: 'inactive',
      time_ns: '2',
    })

    render(<AppDataProvider><VehiclesPage /></AppDataProvider>)
    const status = await screen.findByRole('combobox', { name: 'Status for V-1' })
    fireEvent.mouseDown(status)
    fireEvent.click(await screen.findByRole('option', { name: 'Inactive' }))

    await waitFor(() => expect(updateStatus).toHaveBeenCalledWith('veh_1', 'inactive'))
    await screen.findByText('Vehicle deactivated.')
    await waitFor(() => expect((screen.getByRole('combobox', { name: 'Status for V-1' }) as HTMLInputElement).textContent).toContain('Inactive'))
  })
})
