// @vitest-environment jsdom
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { AppDataProvider, useAppData } from '../contexts/AppDataContext'
import { useApiRecovery } from './useApiRecovery'

function RecoveryProbe({ onRetry }: { onRetry: () => void }) {
  const { apiStatus, setApiStatus } = useAppData()
  useApiRecovery(onRetry)
  return (
    <>
      <output>{apiStatus}</output>
      <button onClick={() => setApiStatus('offline')}>Set offline</button>
      <button onClick={() => setApiStatus('online')}>Set online</button>
    </>
  )
}

describe('useApiRecovery', () => {
  it('reloads page data when the API recovers from offline', () => {
    const onRetry = vi.fn()
    render(<AppDataProvider><RecoveryProbe onRetry={onRetry} /></AppDataProvider>)

    fireEvent.click(screen.getByRole('button', { name: 'Set offline' }))
    fireEvent.click(screen.getByRole('button', { name: 'Set online' }))

    expect(onRetry).toHaveBeenCalledTimes(1)
  })
})
