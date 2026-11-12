// @vitest-environment jsdom
import { DashboardOutlined } from '@mui/icons-material'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { AppDataProvider } from '../contexts/AppDataContext'
import { AppShell } from './AppShell'

describe('AppShell connection status', () => {
  it('distinguishes initial checks and connections from offline states', () => {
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
  })
})
