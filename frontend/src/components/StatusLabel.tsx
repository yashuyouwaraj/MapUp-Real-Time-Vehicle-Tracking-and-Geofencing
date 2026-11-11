import { Chip } from '@mui/material'

export function StatusLabel({ status }: { status: string }) {
  const normalized = status.toLowerCase()
  const color = normalized === 'active' || normalized === 'inside'
    ? 'success'
    : normalized === 'inactive' || normalized === 'outside'
      ? 'default'
      : 'warning'
  return <Chip size="small" label={status} color={color} variant={color === 'default' ? 'outlined' : 'filled'} />
}
