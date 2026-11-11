package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/alert"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/repository"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/vehicle"
	websockethub "github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/websocket"
)

func TestWebsocketPublishesCommittedMatchingAlertsAndRecoversPendingAlert(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()
	alertRepository := repository.NewAlertRepository(fixture.pool)

	activeEntry, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID,
		EventType:  "entry",
	})
	if err != nil {
		t.Fatalf("create active entry rule: %v", err)
	}
	inactiveEntry, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID,
		VehicleID:  &fixture.vehicleID,
		EventType:  "entry",
	})
	if err != nil {
		t.Fatalf("create vehicle-specific entry rule: %v", err)
	}
	if _, err := fixture.adminPool.Exec(ctx, `UPDATE alert_rules SET status = 'inactive' WHERE id = $1`, inactiveEntry.ID); err != nil {
		t.Fatalf("deactivate vehicle-specific rule: %v", err)
	}
	inactiveExit, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID,
		VehicleID:  &fixture.vehicleID,
		EventType:  "exit",
	})
	if err != nil {
		t.Fatalf("create vehicle-specific exit rule: %v", err)
	}
	if _, err := fixture.adminPool.Exec(ctx, `UPDATE alert_rules SET status = 'inactive' WHERE id = $1`, inactiveExit.ID); err != nil {
		t.Fatalf("deactivate vehicle-specific exit rule: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := websockethub.NewHub(logger)
	dispatcher := alert.NewDispatcher(alertRepository, hub, logger, 100*time.Millisecond)
	dispatchCtx, cancelDispatch := context.WithCancel(ctx)
	dispatchDone := make(chan struct{})
	go func() {
		defer close(dispatchDone)
		dispatcher.Run(dispatchCtx)
	}()
	t.Cleanup(func() {
		cancelDispatch()
		<-dispatchDone
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = hub.Shutdown(shutdownCtx)
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ws/alerts", hub.Handler)
	server := httptest.NewServer(router)
	defer server.Close()
	conn := connectIntegrationWebsocket(t, server)
	defer conn.Close()
	waitForHubClients(t, hub, 1)
	messages := collectWebsocketMessages(conn)
	locationService := vehicle.NewLocationService(fixture.repository, dispatcher)

	for _, coordinates := range [][2]float64{{0.5, 0.5}, {0.5, 0.4}, {2, 2}} {
		if _, err := locationService.Update(ctx, fixture.location(coordinates[0], coordinates[1])); err != nil {
			t.Fatalf("update location at %v: %v", coordinates, err)
		}
		assertNoWebsocketAlert(t, messages)
	}
	if got := fixture.alertCount(t); got != 0 {
		t.Fatalf("first update, unchanged membership, and inactive exit generated %d alerts, want 0", got)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	functionName := "test_delay_alert_" + suffix
	triggerName := "test_delay_alert_trigger_" + suffix
	t.Cleanup(func() {
		_, _ = fixture.adminPool.Exec(context.Background(), `DROP TRIGGER IF EXISTS `+triggerName+` ON alerts`)
		_, _ = fixture.adminPool.Exec(context.Background(), `DROP FUNCTION IF EXISTS `+functionName+`()`)
	})
	if _, err := fixture.adminPool.Exec(ctx, `
		CREATE FUNCTION `+functionName+`() RETURNS trigger
		LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM pg_sleep(0.7);
			RETURN NEW;
		END;
		$$
	`); err != nil {
		t.Fatalf("create alert delay function: %v", err)
	}
	if _, err := fixture.adminPool.Exec(ctx, `
		CREATE TRIGGER `+triggerName+`
		BEFORE INSERT ON alerts
		FOR EACH ROW EXECUTE FUNCTION `+functionName+`()
	`); err != nil {
		t.Fatalf("create alert delay trigger: %v", err)
	}

	type updateResult struct {
		err error
	}
	updateDone := make(chan updateResult, 1)
	go func() {
		_, err := locationService.Update(ctx, fixture.location(0.5, 0.5))
		updateDone <- updateResult{err: err}
	}()
	select {
	case message := <-messages:
		t.Fatalf("received alert before location transaction completed: %s", message)
	case <-time.After(150 * time.Millisecond):
	}
	select {
	case result := <-updateDone:
		if result.err != nil {
			t.Fatalf("entry location update: %v", result.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("entry location update did not finish")
	}
	entryMessage := receiveWebsocketAlert(t, messages)
	assertREADMEAlertPayload(t, entryMessage, "entry")
	if got := fixture.alertCount(t); got != 1 {
		t.Fatalf("persisted alert count after entry = %d, want 1", got)
	}
	var deliveredAt *time.Time
	if err := fixture.pool.QueryRow(ctx, `
		SELECT delivered_at FROM alerts WHERE alert_rule_id = $1
	`, activeEntry.ID).Scan(&deliveredAt); err != nil {
		t.Fatalf("read delivered_at after websocket write: %v", err)
	}
	if deliveredAt == nil {
		t.Fatal("alert delivered to the connected client was not marked delivered")
	}

	activeExit, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID,
		EventType:  "exit",
	})
	if err != nil {
		t.Fatalf("create active exit rule: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close first websocket client: %v", err)
	}
	waitForHubClients(t, hub, 0)
	if _, err := locationService.Update(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("exit location update without clients: %v", err)
	}
	waitForPendingAlert(t, fixture, activeExit.ID)
	if got := fixture.alertCount(t); got != 2 {
		t.Fatalf("persisted alert count after offline exit = %d, want 2", got)
	}

	reconnected := connectIntegrationWebsocket(t, server)
	defer reconnected.Close()
	waitForHubClients(t, hub, 1)
	exitMessages := collectWebsocketMessages(reconnected)
	exitMessage := receiveWebsocketAlert(t, exitMessages)
	assertREADMEAlertPayload(t, exitMessage, "exit")
	waitForDeliveredAlert(t, fixture, activeExit.ID)
}

func connectIntegrationWebsocket(t *testing.T, server *httptest.Server) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"
	conn, response, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		if response != nil {
			t.Fatalf("dial websocket: %v (status %d)", err, response.StatusCode)
		}
		t.Fatalf("dial websocket: %v", err)
	}
	return conn
}

func collectWebsocketMessages(conn *websocket.Conn) <-chan []byte {
	messages := make(chan []byte, 8)
	go func() {
		defer close(messages)
		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}
			messages <- message
		}
	}()
	return messages
}

func receiveWebsocketAlert(t *testing.T, messages <-chan []byte) []byte {
	t.Helper()
	select {
	case message, ok := <-messages:
		if !ok {
			t.Fatal("websocket closed before alert arrived")
		}
		return message
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for websocket alert")
		return nil
	}
}

func assertNoWebsocketAlert(t *testing.T, messages <-chan []byte) {
	t.Helper()
	select {
	case message, ok := <-messages:
		if ok {
			t.Fatalf("unexpected websocket alert: %s", message)
		}
	case <-time.After(100 * time.Millisecond):
	}
}

func assertREADMEAlertPayload(t *testing.T, message []byte, eventType string) {
	t.Helper()
	var payload struct {
		EventID   string          `json:"event_id"`
		EventType string          `json:"event_type"`
		Timestamp time.Time       `json:"timestamp"`
		Vehicle   json.RawMessage `json:"vehicle"`
		Geofence  json.RawMessage `json:"geofence"`
		Location  json.RawMessage `json:"location"`
	}
	if err := json.Unmarshal(message, &payload); err != nil {
		t.Fatalf("decode alert message: %v", err)
	}
	if payload.EventID == "" || payload.EventType != eventType || payload.Timestamp.IsZero() {
		t.Fatalf("unexpected alert header: %+v", payload)
	}
	assertObjectKeys(t, payload.Vehicle, "vehicle_id", "vehicle_number", "driver_name")
	assertObjectKeys(t, payload.Geofence, "geofence_id", "geofence_name", "category")
	assertObjectKeys(t, payload.Location, "latitude", "longitude")
}

func assertObjectKeys(t *testing.T, object json.RawMessage, expected ...string) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(object, &fields); err != nil {
		t.Fatalf("decode nested object: %v", err)
	}
	if len(fields) != len(expected) {
		t.Fatalf("nested object has keys %v, want exactly %v", fields, expected)
	}
	for _, key := range expected {
		if _, ok := fields[key]; !ok {
			t.Errorf("nested object is missing %q", key)
		}
	}
}

func waitForHubClients(t *testing.T, hub *websockethub.Hub, expected int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.ClientCount() == expected {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("websocket client count = %d, want %d", hub.ClientCount(), expected)
}

func waitForPendingAlert(t *testing.T, fixture *locationFixture, ruleID string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var deliveredAt *time.Time
		err := fixture.pool.QueryRow(context.Background(), `
			SELECT delivered_at FROM alerts WHERE alert_rule_id = $1 ORDER BY created_at DESC LIMIT 1
		`, ruleID).Scan(&deliveredAt)
		if err == nil && deliveredAt == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("alert without connected clients was not left pending")
}

func waitForDeliveredAlert(t *testing.T, fixture *locationFixture, ruleID string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var deliveredAt *time.Time
		err := fixture.pool.QueryRow(context.Background(), `
			SELECT delivered_at FROM alerts WHERE alert_rule_id = $1 ORDER BY created_at DESC LIMIT 1
		`, ruleID).Scan(&deliveredAt)
		if err == nil && deliveredAt != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("recovered alert was not marked delivered after websocket write")
}
