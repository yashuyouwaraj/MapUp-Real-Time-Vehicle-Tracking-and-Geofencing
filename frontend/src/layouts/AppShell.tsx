import {
  AppBar,
  Avatar,
  Badge,
  Box,
  Chip,
  Divider,
  Drawer,
  IconButton,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Toolbar,
  Tooltip,
  Typography,
  useMediaQuery,
  useTheme,
} from '@mui/material'
import {
  Brightness4Outlined,
  Brightness7Outlined,
  LogoutOutlined,
  MenuOutlined,
  NotificationsOutlined,
  WifiTetheringOutlined,
} from '@mui/icons-material'
import { NavLink, useLocation } from 'react-router-dom'
import { useAppData, type ApiStatus } from '../contexts/AppDataContext'
import type { WebSocketStatus } from '../contexts/WebSocketContext'

interface NavigationItem {
  label: string
  path: string
  icon: React.ReactNode
}

interface AppShellProps {
  children: React.ReactNode
  title: string
  navigation: NavigationItem[]
  drawerOpen: boolean
  onDrawerClose: () => void
  onMenuClick: () => void
  themeMode: 'light' | 'dark'
  onThemeToggle: () => void
  websocketStatus: WebSocketStatus
  apiStatus: ApiStatus
  onLogout: () => void
}

export function AppShell({
  children,
  title,
  navigation,
  drawerOpen,
  onDrawerClose,
  onMenuClick,
  themeMode,
  onThemeToggle,
  websocketStatus,
  apiStatus,
  onLogout,
}: AppShellProps) {
  const theme = useTheme()
  const mobile = useMediaQuery(theme.breakpoints.down('md'))
  const location = useLocation()
  const { alerts } = useAppData()
  const nav = (
    <Box className="sidebar-content">
      <Box className="brand-lockup">
        <Box className="brand-mark">M</Box>
        <Box>
          <Typography className="brand-name">MapUp</Typography>
          <Typography className="brand-caption">FLEET OPERATIONS</Typography>
        </Box>
      </Box>
      <Typography className="nav-overline">WORKSPACE</Typography>
      <List className="nav-list" disablePadding>
        {navigation.map((item) => {
          const selected = item.path === '/'
            ? location.pathname === '/'
            : location.pathname.startsWith(item.path)
          return (
            <ListItemButton
              key={item.path}
              component={NavLink}
              to={item.path}
              selected={selected}
              onClick={mobile ? onDrawerClose : undefined}
              className="nav-item"
            >
              <ListItemIcon>{item.icon}</ListItemIcon>
              <ListItemText primary={item.label} />
            </ListItemButton>
          )
        })}
      </List>
      <Box className="sidebar-bottom">
        <Divider />
        <Box className="sidebar-live">
          <Box className={`live-pip ${websocketStatus === 'connected' ? 'is-live' : ''}`} />
          <Box>
            <Typography variant="body2" sx={{ fontWeight: 600 }}>Alert stream</Typography>
            <Typography variant="caption" color="text.secondary">
              {websocketStatus === 'connected' ? 'Connected'
                : websocketStatus === 'disconnected' ? 'Disconnected'
                  : websocketStatus === 'connecting' ? 'Connecting' : 'Reconnecting'}
            </Typography>
          </Box>
        </Box>
        <Typography className="sidebar-version">MAPUP OPERATIONS · 1.0</Typography>
      </Box>
    </Box>
  )

  return (
    <Box className="app-shell">
      {mobile ? (
        <Drawer open={drawerOpen} onClose={onDrawerClose} className="mobile-drawer">
          {nav}
        </Drawer>
      ) : (
        <Drawer variant="permanent" open className="desktop-drawer">
          {nav}
        </Drawer>
      )}
      <Box className="main-column">
        <AppBar position="sticky" color="inherit" elevation={0} className="app-header">
          <Toolbar className="header-toolbar">
            {mobile && (
              <IconButton aria-label="Open navigation" onClick={onMenuClick} edge="start">
                <MenuOutlined />
              </IconButton>
            )}
            <Box className="header-title">
              <Typography variant="h2">{title}</Typography>
              <Typography variant="caption" color="text.secondary" className="header-breadcrumb">
                OPERATIONS / {title.toUpperCase()}
              </Typography>
            </Box>
            <Box className="header-status">
              <StatusChip
                label={apiStatus === 'checking' ? 'Checking API' : apiStatus === 'online' ? 'API online' : 'API offline'}
                state={apiStatus === 'checking' ? 'pending' : apiStatus === 'online' ? 'up' : 'down'}
              />
              <StatusChip
                label={websocketStatus === 'connected' ? 'Live connected'
                  : websocketStatus === 'disconnected' ? 'Live offline'
                    : websocketStatus === 'connecting' ? 'Live connecting' : 'Live reconnecting'}
                state={websocketStatus === 'connected' ? 'up'
                  : websocketStatus === 'disconnected' ? 'down' : 'pending'}
                icon={<WifiTetheringOutlined />}
              />
            </Box>
            <Tooltip title={`Switch to ${themeMode === 'light' ? 'dark' : 'light'} mode`}>
              <IconButton onClick={onThemeToggle} aria-label="Toggle color theme">
                {themeMode === 'light' ? <Brightness4Outlined /> : <Brightness7Outlined />}
              </IconButton>
            </Tooltip>
            <Tooltip title={`${alerts.length} live alerts this session`}>
              <IconButton aria-label={`${alerts.length} live alerts`}>
                <Badge badgeContent={alerts.length} color="secondary" max={99}>
                  <NotificationsOutlined />
                </Badge>
              </IconButton>
            </Tooltip>
            <Tooltip title="Sign out">
              <IconButton aria-label="Sign out" onClick={onLogout}>
                <LogoutOutlined />
              </IconButton>
            </Tooltip>
            <Divider orientation="vertical" flexItem className="header-divider" />
            <Avatar className="profile-avatar"><Typography variant="caption">OP</Typography></Avatar>
            {!mobile && (
              <Box className="profile-label">
                <Typography variant="body2" sx={{ fontWeight: 600 }}>Operations</Typography>
                <Typography variant="caption" color="text.secondary">Fleet manager</Typography>
              </Box>
            )}
          </Toolbar>
        </AppBar>
        <Box component="main" className="main-content">
          {children}
        </Box>
      </Box>
    </Box>
  )
}

function StatusChip({
  label,
  state,
  icon,
}: {
  label: string
  state: 'up' | 'down' | 'pending'
  icon?: React.ReactElement
}) {
  return (
    <Chip
      size="small"
      icon={icon}
      label={label}
      className={`connection-chip connection-${state}`}
      variant="outlined"
    />
  )
}
