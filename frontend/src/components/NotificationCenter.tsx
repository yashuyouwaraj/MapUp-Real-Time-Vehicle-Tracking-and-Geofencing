import { useState } from 'react'
import {
  Alert,
  Badge,
  Box,
  Button,
  CircularProgress,
  Divider,
  IconButton,
  List,
  ListItemButton,
  ListItemText,
  Popover,
  Tooltip,
  Typography,
} from '@mui/material'
import NotificationsOutlined from '@mui/icons-material/NotificationsOutlined'
import { useNavigate } from 'react-router-dom'
import { useAppData } from '../contexts/AppDataContext'
import type { LiveAlert } from '../types/api'

export function NotificationCenter() {
  const navigate = useNavigate()
  const {
    notifications,
    readNotificationIDs,
    unreadNotificationCount,
    notificationsLoading,
    notificationError,
    markNotificationRead,
    markAllNotificationsRead,
  } = useAppData()
  const unreadNotifications = notifications.filter(
    ({ event_id }) => !readNotificationIDs.has(event_id),
  )
  const [anchorEl, setAnchorEl] = useState<HTMLButtonElement | null>(null)
  const open = Boolean(anchorEl)

  const openOrClose = (event: React.MouseEvent<HTMLButtonElement>) => {
    setAnchorEl((current) => current ? null : event.currentTarget)
  }
  const close = () => setAnchorEl(null)
  const openAlertHistory = (notification: LiveAlert) => {
    markNotificationRead(notification.event_id)
    close()
    navigate('/alerts')
  }

  return (
    <>
      <Tooltip title="Notifications">
        <IconButton
          aria-label={unreadNotificationCount > 0
            ? `Notifications (${unreadNotificationCount} unread)`
            : 'Notifications'}
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-controls={open ? 'notification-center-panel' : undefined}
          onClick={openOrClose}
        >
          <Badge
            badgeContent={unreadNotificationCount}
            color="secondary"
            max={99}
            invisible={unreadNotificationCount === 0}
          >
            <NotificationsOutlined />
          </Badge>
        </IconButton>
      </Tooltip>
      <Popover
        open={open}
        anchorEl={anchorEl}
        onClose={close}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
        slotProps={{ paper: { className: 'notification-popover-paper' } }}
      >
        <Box
          id="notification-center-panel"
          role="dialog"
          aria-label="Notifications"
          className="notification-center"
        >
          <Box className="notification-center-heading">
            <Box className="notification-heading-content">
              <Box className="notification-heading-icon" aria-hidden="true">
                <NotificationsOutlined />
              </Box>
              <Box>
                <Typography variant="subtitle1" sx={{ fontWeight: 650 }}>Notifications</Typography>
                <Typography variant="caption" color="text.secondary">
                  {unreadNotificationCount > 0
                    ? `${unreadNotificationCount} unread`
                    : 'All caught up'}
                </Typography>
              </Box>
            </Box>
            {unreadNotificationCount > 0 && (
              <Button size="small" variant="text" onClick={markAllNotificationsRead}>
                Mark all as read
              </Button>
            )}
          </Box>
          <Divider />
          {notificationError && <Alert severity="warning" className="notification-error">{notificationError}</Alert>}
          {notificationsLoading && notifications.length === 0 ? (
            <Box className="notification-empty">
              <CircularProgress size={20} />
              <Typography variant="body2" color="text.secondary">Loading recent events…</Typography>
            </Box>
          ) : unreadNotifications.length === 0 ? (
            <Box className="notification-empty">
              <NotificationsOutlined color="disabled" />
              <Typography variant="body2" sx={{ fontWeight: 600 }}>
                {notifications.length > 0 ? 'No unread notifications' : 'No geofence notifications'}
              </Typography>
              <Typography variant="caption" color="text.secondary">
                {notifications.length > 0
                  ? 'You’re all caught up. New entry and exit events will appear here.'
                  : 'New entry and exit events will appear here.'}
              </Typography>
            </Box>
          ) : (
            <List disablePadding className="notification-list">
              {unreadNotifications.map((notification) => {
                return (
                  <ListItemButton
                    key={notification.event_id}
                    component="button"
                    aria-label={`Unread ${notification.event_type} event for ${notification.vehicle.vehicle_number || notification.vehicle.vehicle_id} at ${notification.geofence.geofence_name}`}
                    className="notification-item"
                    onClick={() => openAlertHistory(notification)}
                  >
                    <Box className="notification-state-dot" aria-hidden="true" />
                    <ListItemText
                      primary={
                        <Typography variant="body2" className="notification-event-title">
                          {notification.vehicle.vehicle_number || notification.vehicle.vehicle_id}
                          {' · '}
                          {notification.event_type === 'entry' ? 'Entry' : 'Exit'}
                        </Typography>
                      }
                      secondary={
                        <>
                          <span>{notification.geofence.geofence_name}</span>
                          <br />
                          <span>{formatTimestamp(notification.timestamp)}</span>
                        </>
                      }
                    />
                  </ListItemButton>
                )
              })}
            </List>
          )}
        </Box>
      </Popover>
    </>
  )
}

function formatTimestamp(value: string) {
  const timestamp = new Date(value)
  return Number.isNaN(timestamp.getTime()) ? value : timestamp.toLocaleString()
}
