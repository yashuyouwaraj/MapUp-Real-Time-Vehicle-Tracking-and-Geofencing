import { useEffect, useRef } from 'react'
import { useAppData } from '../contexts/AppDataContext'

export function useApiRecovery(retry: () => void | Promise<void>) {
  const { apiStatus } = useAppData()
  const previousStatus = useRef(apiStatus)

  useEffect(() => {
    const recovered = previousStatus.current === 'offline' && apiStatus === 'online'
    previousStatus.current = apiStatus
    if (recovered) void retry()
  }, [apiStatus, retry])

  return apiStatus === 'offline'
}
