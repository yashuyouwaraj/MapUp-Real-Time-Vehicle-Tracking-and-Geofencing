package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/alert"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/config"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/database"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/geofence"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/handlers"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/ratelimit"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/repository"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/vehicle"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/violation"
	websockethub "github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/websocket"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/migrations"
)

const requestStartedAtKey = "request_started_at"
const schemaMigrationTimeout = 2 * time.Minute

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	gin.SetMode(cfg.GinMode)
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 5*time.Second)
	pool, err := database.NewPool(startupCtx, cfg.DatabaseURL, cfg.DatabaseConnectTimeout)
	cancelStartup()
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	migrationCtx, cancelMigrations := context.WithTimeout(context.Background(), schemaMigrationTimeout)
	err = migrations.Run(migrationCtx, pool, logger)
	cancelMigrations()
	if err != nil {
		return fmt.Errorf("run database migrations: %w", err)
	}

	sessionRepository := repository.NewSessionRepository(pool)
	accountRepository := repository.NewAccountRepository(pool)
	sessionCheckCtx, cancelSessionCheck := context.WithTimeout(context.Background(), 5*time.Second)
	err = sessionRepository.CheckSchema(sessionCheckCtx)
	cancelSessionCheck()
	if err != nil {
		return fmt.Errorf("check authentication session schema: %w", err)
	}
	authenticator, err := auth.New(
		cfg.AuthUsername,
		cfg.AuthPassword,
		cfg.AuthSigningKey,
		cfg.AuthCookieSecure,
		sessionRepository,
		accountRepository,
	)
	if err != nil {
		return fmt.Errorf("configure authentication: %w", err)
	}
	ticketStore, err := auth.NewWebSocketTicketStore(cfg.WebSocketTicketTTL)
	if err != nil {
		return fmt.Errorf("configure WebSocket tickets: %w", err)
	}

	originPolicy := auth.OriginPolicy{
		AllowedOrigins: cfg.AllowedFrontendOrigins,
		ExpectedHost:   cfg.ExpectedRenderHost,
		ProxySecret:    cfg.VercelProxySecret,
	}
	router := newRouter(logger, cfg.RequestTimeout, originPolicy)
	hub := websockethub.NewHub(logger)
	router.GET("/health", handlers.Health)
	router.GET("/ready", handlers.Readiness(pool))
	router.POST("/auth/login", authenticator.Login)
	registrationLimiter := ratelimit.NewKeyedWindowLimiter(5, time.Hour, 10000)
	router.POST(
		"/auth/register",
		auth.RegistrationRateLimit(registrationLimiter, cfg.VercelProxySecret),
		authenticator.Register,
	)
	router.GET("/auth/session", authenticator.Session)
	router.POST("/auth/logout", authenticator.LogoutHandler(func(session auth.Session) {
		ticketStore.RevokeSession(session)
		hub.RevokeSession(session)
	}))
	router.POST("/auth/ws-ticket", authenticator.Middleware(), authenticator.WebSocketTicketHandler(ticketStore))
	business := router.Group("")
	business.Use(authenticator.Middleware())
	geofenceRepository := repository.NewGeofenceRepository(pool)
	geofenceService := geofence.NewService(geofenceRepository)
	geofenceHandler := handlers.NewGeofenceHandler(geofenceService, logger)
	business.POST("/geofences", geofenceHandler.Create)
	business.GET("/geofences", geofenceHandler.List)
	vehicleRepository := repository.NewVehicleRepository(pool)
	vehicleService := vehicle.NewService(vehicleRepository)
	vehicleHandler := handlers.NewVehicleHandler(vehicleService, logger)
	business.POST("/vehicles", vehicleHandler.Create)
	business.GET("/vehicles", vehicleHandler.List)
	business.PATCH("/vehicles/:vehicle_id/status", vehicleHandler.UpdateStatus)
	alertRepository := repository.NewAlertRepository(pool)
	alertService := alert.NewService(alertRepository)
	alertHandler := handlers.NewAlertHandler(alertService, logger)
	business.POST("/alerts/configure", alertHandler.Configure)
	business.GET("/alerts", alertHandler.List)
	business.GET("/alerts/history", alertHandler.History)
	business.PATCH("/alerts/:alert_id/status", alertHandler.UpdateStatus)
	dispatcher := alert.NewDispatcher(alertRepository, hub, logger, time.Second)
	dispatcherCtx, cancelDispatcher := context.WithCancel(context.Background())
	dispatcherDone := make(chan struct{})
	go func() {
		defer close(dispatcherDone)
		dispatcher.Run(dispatcherCtx)
	}()
	sessionCleanupCtx, cancelSessionCleanup := context.WithCancel(context.Background())
	sessionCleanupDone := make(chan struct{})
	go func() {
		defer close(sessionCleanupDone)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-sessionCleanupCtx.Done():
				return
			case <-ticker.C:
				cleanupCtx, cancel := context.WithTimeout(sessionCleanupCtx, 5*time.Second)
				if err := sessionRepository.CleanupExpired(cleanupCtx); err != nil {
					logger.Error("clean expired authentication sessions", "error", err)
				}
				cancel()
			}
		}
	}()
	defer func() {
		cancelDispatcher()
		<-dispatcherDone
		cancelSessionCleanup()
		<-sessionCleanupDone
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := hub.Shutdown(shutdownCtx); err != nil {
			logger.Error("shut down websocket hub", "error", err)
		}
	}()
	locationService := vehicle.NewLocationService(vehicleRepository, dispatcher)
	locationHandler := handlers.NewVehicleLocationHandler(locationService, logger)
	locationLimiter := ratelimit.NewWindowLimiter(cfg.LocationRateLimitMax, cfg.LocationRateLimitWindow)
	business.POST("/vehicles/location", handlers.LocationRateLimit(locationLimiter), locationHandler.Update)
	business.GET("/vehicles/location/:vehicle_id", locationHandler.Get)
	router.GET("/ws/alerts", hub.AuthenticatedHandler(websockethub.AccessControl{
		Tickets:            ticketStore,
		SessionInfo:        authenticator.SessionInfo,
		AllowedOrigins:     cfg.AllowedFrontendOrigins,
		ExpectedRenderHost: cfg.ExpectedRenderHost,
		RequireTickets:     len(cfg.AllowedFrontendOrigins) > 0,
	}))
	violationRepository := repository.NewViolationRepository(pool)
	violationService := violation.NewService(violationRepository)
	violationHandler := handlers.NewViolationHandler(violationService, logger)
	business.GET("/violations/history", violationHandler.History)

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.ServerHost, cfg.ServerPort),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", "port", cfg.ServerPort)
		err := server.ListenAndServe()
		if !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-shutdownCtx.Done():
		logger.Info("shutting down HTTP server")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			return fmt.Errorf("shut down HTTP server: %w", err)
		}
		cancelDispatcher()
		select {
		case <-dispatcherDone:
		case <-ctx.Done():
			return fmt.Errorf("stop alert dispatcher: %w", ctx.Err())
		}
		if err := hub.Shutdown(ctx); err != nil {
			return err
		}
		if err := <-serverErr; err != nil {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	}
}

func newRouter(logger *slog.Logger, requestTimeout time.Duration, originPolicies ...auth.OriginPolicy) *gin.Engine {
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(
		noStoreResponses(),
		gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, recovered any) {
			logger.Error(
				"recovered from HTTP handler panic",
				"panic_type", fmt.Sprintf("%T", recovered),
				"path", c.Request.URL.Path,
			)
			if !c.Writer.Written() {
				handlers.WriteAPIError(
					c,
					http.StatusInternalServerError,
					"internal server error",
					requestStartedAt(c),
				)
			}
			c.Abort()
		}),
		gin.Logger(),
		requestContextMiddleware(requestTimeout),
		auth.OriginCheckMiddleware(originPolicies...),
	)
	router.NoRoute(func(c *gin.Context) {
		handlers.WriteAPIError(c, http.StatusNotFound, "not found", requestStartedAt(c))
	})
	router.NoMethod(func(c *gin.Context) {
		handlers.WriteAPIError(c, http.StatusMethodNotAllowed, "method not allowed", requestStartedAt(c))
	})
	return router
}

func noStoreResponses() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Next()
	}
}

func requestContextMiddleware(requestTimeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(requestStartedAtKey, time.Now())
		if c.Request.URL.Path == "/ws/alerts" {
			c.Next()
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func requestStartedAt(c *gin.Context) time.Time {
	if value, exists := c.Get(requestStartedAtKey); exists {
		if startedAt, ok := value.(time.Time); ok {
			return startedAt
		}
	}
	return time.Now()
}
