import { Alert, Box, Button, CircularProgress, Skeleton, Typography } from '@mui/material'
import RefreshOutlined from '@mui/icons-material/RefreshOutlined'

export function LoadingState({ label = 'Loading data' }: { label?: string }) {
  return (
    <Box className="loading-state" role="status">
      <CircularProgress size={22} />
      <Typography color="text.secondary">{label}</Typography>
    </Box>
  )
}

export function CardSkeleton({ count = 3 }: { count?: number }) {
  return (
    <Box className="skeleton-grid">
      {Array.from({ length: count }, (_, index) => (
        <Skeleton key={index} variant="rounded" height={130} />
      ))}
    </Box>
  )
}

export function ErrorState({
  message,
  onRetry,
  stale = false,
}: {
  message: string
  onRetry?: () => void
  stale?: boolean
}) {
  return (
    <Alert
      severity={stale ? 'warning' : 'error'}
      action={onRetry ? (
        <Button color="inherit" size="small" startIcon={<RefreshOutlined />} onClick={onRetry}>
          Retry
        </Button>
      ) : undefined}
    >
      {stale ? `Showing the last successful data. Refresh failed: ${message}` : message}
    </Alert>
  )
}

export function EmptyState({ title, description }: { title: string; description: string }) {
  return (
    <Box className="empty-state">
      <Typography variant="h3">{title}</Typography>
      <Typography color="text.secondary">{description}</Typography>
    </Box>
  )
}
