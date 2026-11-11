import { Box, Card, CardContent, Typography } from '@mui/material'

export function MetricCard({
  label,
  value,
  detail,
  icon,
}: {
  label: string
  value: string | number
  detail?: string
  icon: React.ReactNode
}) {
  return (
    <Card className="metric-card">
      <CardContent>
        <Box className="metric-top">
          <Typography variant="body2" color="text.secondary">{label}</Typography>
          <Box className="metric-icon">{icon}</Box>
        </Box>
        <Typography className="metric-value">{value}</Typography>
        {detail && <Typography variant="caption" color="text.secondary">{detail}</Typography>}
      </CardContent>
    </Card>
  )
}
