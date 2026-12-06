import { useState, type FormEvent } from 'react'
import { Alert, Box, Button, Card, CardContent, CircularProgress, TextField, Typography } from '@mui/material'
import { getErrorMessage } from '../api/client'
import type { RegisterAccountRequest } from '../types/api'

export function RegistrationPage({
  onRegister,
  onLogin,
}: {
  onRegister: (input: RegisterAccountRequest) => Promise<void>
  onLogin: () => void
}) {
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [registered, setRegistered] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    if (password !== confirmPassword) {
      setError('Passwords do not match.')
      return
    }
    setSubmitting(true)
    try {
      await onRegister({
        username: username.trim().toLowerCase(),
        email: email.trim().toLowerCase(),
        password,
        confirm_password: confirmPassword,
      })
      setPassword('')
      setConfirmPassword('')
      setRegistered(true)
    } catch (reason) {
      setError(getErrorMessage(reason))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Box className="login-page">
      <Card className="login-card registration-card">
        <CardContent>
          <Box className="login-brand">
            <Box component="img" className="brand-logo" src="/mapup-logo.png" alt="MapUp" />
            <Typography variant="caption" color="text.secondary" className="brand-caption">FLEET OPERATIONS</Typography>
          </Box>
          <Typography variant="h2">Create account</Typography>
          <Typography color="text.secondary" sx={{ mt: 0.5, mb: 2.5 }}>
            Register to access the operations workspace.
          </Typography>
          {registered ? (
            <>
              <Alert severity="success" sx={{ mb: 2 }}>Account created. You can now sign in.</Alert>
              <Button fullWidth variant="contained" onClick={onLogin}>Back to sign in</Button>
            </>
          ) : (
            <>
              {error && <Alert severity="error" sx={{ mb: 2 }}>{error}</Alert>}
              <Box component="form" onSubmit={(event) => void submit(event)} className="login-form">
                <TextField
                  label="Username"
                  autoComplete="username"
                  value={username}
                  onChange={(event) => setUsername(event.target.value)}
                  slotProps={{ htmlInput: { minLength: 3, maxLength: 32, pattern: '[A-Za-z0-9][A-Za-z0-9._-]*' } }}
                  helperText="3-32 letters, numbers, dots, underscores, or hyphens."
                  required
                  fullWidth
                  autoFocus
                />
                <TextField
                  label="Email"
                  type="email"
                  autoComplete="email"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                  slotProps={{ htmlInput: { maxLength: 254 } }}
                  required
                  fullWidth
                />
                <TextField
                  label="Password"
                  type="password"
                  autoComplete="new-password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  slotProps={{ htmlInput: { minLength: 12, maxLength: 72 } }}
                  helperText="Use at least 12 characters (maximum 72 bytes)."
                  required
                  fullWidth
                />
                <TextField
                  label="Confirm password"
                  type="password"
                  autoComplete="new-password"
                  value={confirmPassword}
                  onChange={(event) => setConfirmPassword(event.target.value)}
                  slotProps={{ htmlInput: { minLength: 12, maxLength: 72 } }}
                  required
                  fullWidth
                />
                <Button type="submit" variant="contained" disabled={submitting}>
                  {submitting ? <CircularProgress size={20} color="inherit" /> : 'Create account'}
                </Button>
              </Box>
              <Button fullWidth sx={{ mt: 1.5 }} onClick={onLogin}>Back to sign in</Button>
            </>
          )}
        </CardContent>
      </Card>
    </Box>
  )
}
