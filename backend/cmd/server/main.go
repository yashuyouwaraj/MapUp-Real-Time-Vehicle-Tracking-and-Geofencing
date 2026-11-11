package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/alert"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/config"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/database"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/geofence"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/handlers"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/repository"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/vehicle"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/violation"
	websockethub "github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/websocket"
)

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
	pool, err := database.NewPool(startupCtx, cfg.DatabaseURL)
	cancelStartup()
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.GET("/health", handlers.Health)
	router.GET("/ready", handlers.Readiness(pool))
	geofenceRepository := repository.NewGeofenceRepository(pool)
	geofenceService := geofence.NewService(geofenceRepository)
	geofenceHandler := handlers.NewGeofenceHandler(geofenceService, logger)
	router.POST("/geofences", geofenceHandler.Create)
	router.GET("/geofences", geofenceHandler.List)
	vehicleRepository := repository.NewVehicleRepository(pool)
	vehicleService := vehicle.NewService(vehicleRepository)
	vehicleHandler := handlers.NewVehicleHandler(vehicleService, logger)
	router.POST("/vehicles", vehicleHandler.Create)
	router.GET("/vehicles", vehicleHandler.List)
	alertRepository := repository.NewAlertRepository(pool)
	alertService := alert.NewService(alertRepository)
	alertHandler := handlers.NewAlertHandler(alertService, logger)
	router.POST("/alerts/configure", alertHandler.Configure)
	router.GET("/alerts", alertHandler.List)
	hub := websockethub.NewHub(logger)
	dispatcher := alert.NewDispatcher(alertRepository, hub, logger, time.Second)
	dispatcherCtx, cancelDispatcher := context.WithCancel(context.Background())
	dispatcherDone := make(chan struct{})
	go func() {
		defer close(dispatcherDone)
		dispatcher.Run(dispatcherCtx)
	}()
	defer func() {
		cancelDispatcher()
		<-dispatcherDone
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := hub.Shutdown(shutdownCtx); err != nil {
			logger.Error("shut down websocket hub", "error", err)
		}
	}()
	locationService := vehicle.NewLocationService(vehicleRepository, dispatcher)
	locationHandler := handlers.NewVehicleLocationHandler(locationService, logger)
	router.POST("/vehicles/location", locationHandler.Update)
	router.GET("/vehicles/location/:vehicle_id", locationHandler.Get)
	router.GET("/ws/alerts", hub.Handler)
	violationRepository := repository.NewViolationRepository(pool)
	violationService := violation.NewService(violationRepository)
	violationHandler := handlers.NewViolationHandler(violationService, logger)
	router.GET("/violations/history", violationHandler.History)

	server := &http.Server{
		Addr:              ":" + cfg.ServerPort,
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
