import { useState, type FormEvent } from 'react'
import { Alert, Box, Button, Card, CardContent, CircularProgress, TextField, Typography } from '@mui/material'
import { getErrorMessage } from '../api/client'

export function LoginPage({
  unavailable,
  onLogin,
  onRetry,
}: {
  unavailable: boolean
  onLogin: (username: string, password: string) => Promise<void>
  onRetry: () => Promise<void>
}) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      await onLogin(username, password)
    } catch (reason) {
      setError(getErrorMessage(reason))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Box className="login-page">
      <Card className="login-card">
        <CardContent>
          <Box className="login-brand">
            <Box className="brand-mark">M</Box>
            <Box>
              <Typography variant="h1">MapUp</Typography>
              <Typography variant="caption" color="text.secondary">FLEET OPERATIONS</Typography>
            </Box>
          </Box>
          <Typography variant="h2">Sign in</Typography>
          <Typography color="text.secondary" sx={{ mt: 0.5, mb: 2.5 }}>
            Sign in to access the operations workspace.
          </Typography>
          {unavailable && (
            <Alert severity="warning" sx={{ mb: 2 }}>
              The API session could not be checked. Confirm the backend is running and try again.
              <Button size="small" onClick={() => void onRetry()}>Retry</Button>
            </Alert>
          )}
          {error && <Alert severity="error" sx={{ mb: 2 }}>{error}</Alert>}
          <Box component="form" onSubmit={(event) => void submit(event)} className="login-form">
            <TextField
              label="Username"
              autoComplete="username"
              value={username}
              onChange={(event) => setUsername(event.target.value)}
              required
              fullWidth
              autoFocus
            />
            <TextField
              label="Password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              required
              fullWidth
            />
            <Button type="submit" variant="contained" disabled={submitting}>
              {submitting ? <CircularProgress size={20} color="inherit" /> : 'Sign in'}
            </Button>
          </Box>
        </CardContent>
      </Card>
    </Box>
  )
}
