// @vitest-environment jsdom
import { DashboardOutlined } from '@mui/icons-material'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AppDataProvider } from '../contexts/AppDataContext'
import { AppShell } from './AppShell'

describe('AppShell connection status', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('distinguishes initial checks and connections from offline states', () => {
    vi.spyOn(api, 'alertHistory').mockResolvedValue({
      alerts: [],
      total_count: 0,
      page: 1,
      limit: 100,
      total_pages: 0,
      has_previous: false,
      has_next: false,
      time_ns: '1',
    })
    render(
      <AppDataProvider>
        <MemoryRouter>
          <AppShell
            title="Overview"
            navigation={[{ label: 'Overview', path: '/', icon: <DashboardOutlined /> }]}
            drawerOpen={false}
            onDrawerClose={vi.fn()}
            onMenuClick={vi.fn()}
            themeMode="light"
            onThemeToggle={vi.fn()}
            apiStatus="checking"
            websocketStatus="connecting"
            onLogout={vi.fn()}
          >
            <div>Page</div>
          </AppShell>
        </MemoryRouter>
      </AppDataProvider>,
    )

    expect(screen.getByText('Checking API')).toBeTruthy()
    expect(screen.getByText('Live connecting')).toBeTruthy()
    expect(screen.getByText('Connecting', { exact: true })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Notifications' })).toBeTruthy()
  })
})
