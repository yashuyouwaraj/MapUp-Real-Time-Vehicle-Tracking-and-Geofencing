import { Box, Button, Typography } from '@mui/material'

export function PageHeader({
  eyebrow,
  title,
  description,
  action,
}: {
  eyebrow?: string
  title: string
  description?: string
  action?: React.ReactNode
}) {
  return (
    <Box className="page-heading">
      <Box>
        {eyebrow && <Typography className="eyebrow">{eyebrow}</Typography>}
        <Typography variant="h1">{title}</Typography>
        {description && <Typography color="text.secondary" className="page-description">{description}</Typography>}
      </Box>
      {action && <Box className="heading-action">{action}</Box>}
    </Box>
  )
}

export function PageAction({ children, ...props }: React.ComponentProps<typeof Button>) {
  return <Button variant="contained" {...props}>{children}</Button>
}
