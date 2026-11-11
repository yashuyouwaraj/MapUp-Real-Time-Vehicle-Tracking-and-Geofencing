import { Chip } from '@mui/material'

export function StatusLabel({ status }: { status: string }) {
  const normalized = status.toLowerCase()
  if (normalized === 'active' || normalized === 'inside' || normalized === 'entry') {
    return <Chip size="small" label={status} color="success" variant="outlined" />
  }
  if (normalized === 'exit') {
    return <Chip size="small" label={status} color="primary" variant="outlined" />
  }
  if (normalized === 'delivery zone' || normalized === 'toll zone') {
    return <Chip size="small" label={status} color={normalized === 'toll zone' ? 'secondary' : 'primary'} variant="outlined" />
  }
  if (normalized === 'restricted zone') {
    return <Chip size="small" label={status} color="error" variant="outlined" />
  }
  if (normalized === 'customer area') {
    return <Chip size="small" label={status} color="info" variant="outlined" />
  }
  if (normalized === 'inactive' || normalized === 'outside') {
    return <Chip size="small" label={status} variant="outlined" />
  }
  return <Chip size="small" label={status} color="warning" variant="outlined" />
}
