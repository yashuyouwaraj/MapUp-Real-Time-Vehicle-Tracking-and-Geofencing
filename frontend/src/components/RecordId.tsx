import { Tooltip, Typography } from '@mui/material'

export function RecordId({ value }: { value: string }) {
  const label = value.length > 16 ? `${value.slice(0, 8)}…${value.slice(-4)}` : value

  return (
    <Tooltip title={`Full ID: ${value}`} describeChild>
      <Typography
        component="span"
        variant="caption"
        className="mono-id record-id"
        tabIndex={0}
        aria-label={`Full ID: ${value}`}
        title={value}
      >
        {label}
      </Typography>
    </Tooltip>
  )
}
