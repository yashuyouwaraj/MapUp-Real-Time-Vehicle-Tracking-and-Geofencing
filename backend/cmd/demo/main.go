package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"net/http/cookiejar"
)

const (
	demoVehicleNumber = "DEMO-MAPUP-001"
	demoDriverName    = "MapUp Local Demo Driver"
	demoVehicleType   = "delivery van"
	demoPhone         = "+1-202-555-0147"
	demoGeofenceName  = "MapUp Demo Delivery Zone"
	demoDescription   = "Local API and WebSocket demonstration zone."
)

var (
	demoPolygon = []coordinate{
		{37.7752, -122.4205},
		{37.7752, -122.4195},
		{37.7762, -122.4195},
		{37.7762, -122.4205},
		{37.7752, -122.4205},
	}
	outsidePoint = coordinate{37.7749, -122.4200}
	insidePoint  = coordinate{37.7757, -122.4200}
)

type coordinate [2]float64

type api struct {
	baseURL *url.URL
	client  *http.Client
}

type vehicle struct {
	ID            string `json:"id"`
	VehicleNumber string `json:"vehicle_number"`
	DriverName    string `json:"driver_name"`
	VehicleType   string `json:"vehicle_type"`
	Phone         string `json:"phone"`
	Status        string `json:"status"`
}

type geofence struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Coordinates []coordinate `json:"coordinates"`
	Category    string       `json:"category"`
}

type alertRule struct {
	ID         string  `json:"alert_id"`
	GeofenceID string  `json:"geofence_id"`
	VehicleID  *string `json:"vehicle_id"`
	EventType  string  `json:"event_type"`
	Status     string  `json:"status"`
}

type locationDetails struct {
	CurrentLocation *struct {
		Latitude  float64   `json:"latitude"`
		Longitude float64   `json:"longitude"`
		Timestamp time.Time `json:"timestamp"`
	} `json:"current_location"`
	CurrentGeofences []struct {
		GeofenceID string `json:"geofence_id"`
	} `json:"current_geofences"`
}

type locationUpdate struct {
	CurrentGeofences []struct {
		GeofenceID string `json:"geofence_id"`
		Status     string `json:"status"`
	} `json:"current_geofences"`
}

type violationHistory struct {
	TotalCount int `json:"total_count"`
	Violations []struct {
		EventType  string    `json:"event_type"`
		GeofenceID string    `json:"geofence_id"`
		Timestamp  time.Time `json:"timestamp"`
	} `json:"violations"`
}

type alertEvent struct {
	EventID   string    `json:"event_id"`
	EventType string    `json:"event_type"`
	Timestamp time.Time `json:"timestamp"`
	Vehicle   struct {
		VehicleID     string `json:"vehicle_id"`
		VehicleNumber string `json:"vehicle_number"`
	} `json:"vehicle"`
	Geofence struct {
		GeofenceID   string `json:"geofence_id"`
		GeofenceName string `json:"geofence_name"`
	} `json:"geofence"`
	Location struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"location"`
}

type websocketMessage struct {
	event alertEvent
	err   error
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Demo failed:", err)
		os.Exit(1)
	}
}

func run() error {
	baseURL := flag.String("api-base-url", envOrDefault("MAPUP_API_BASE_URL", "http://127.0.0.1:8080"), "MapUp API base URL")
	seedOnly := flag.Bool("seed-only", false, "Create or reuse demo records without running the location workflow")
	flag.Parse()

	client, err := newAPI(*baseURL)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	username := os.Getenv("AUTH_USERNAME")
	password := os.Getenv("AUTH_PASSWORD")
	if username == "" || password == "" {
		return errors.New("AUTH_USERNAME and AUTH_PASSWORD are required for the demo")
	}
	if err := client.login(ctx, username, password); err != nil {
		return fmt.Errorf("authenticate demo client: %w", err)
	}
	fmt.Println("API authentication: HTTP 200")

	if _, err := client.request(ctx, http.MethodGet, "/ready", nil, nil, nil); err != nil {
		return fmt.Errorf("API readiness check: %w", err)
	}
	fmt.Println("API readiness: HTTP 200")

	vehicles, err := listVehicles(ctx, client)
	if err != nil {
		return err
	}
	var selectedVehicle *vehicle
	for i := range vehicles {
		if vehicles[i].VehicleNumber == demoVehicleNumber {
			if selectedVehicle != nil {
				return fmt.Errorf("multiple vehicles use demo number %q; refusing to choose one", demoVehicleNumber)
			}
			selectedVehicle = &vehicles[i]
		}
	}
	if selectedVehicle != nil {
		if selectedVehicle.DriverName != demoDriverName ||
			selectedVehicle.VehicleType != demoVehicleType ||
			selectedVehicle.Phone != demoPhone ||
			selectedVehicle.Status != "active" {
			return fmt.Errorf("vehicle %q exists with different details or inactive status; refusing to modify it", demoVehicleNumber)
		}
		fmt.Printf("Vehicle reused: %s (%s)\n", selectedVehicle.VehicleNumber, selectedVehicle.ID)
	} else {
		var created struct {
			ID            string `json:"id"`
			VehicleNumber string `json:"vehicle_number"`
			Status        string `json:"status"`
		}
		status, err := client.request(ctx, http.MethodPost, "/vehicles", nil, map[string]string{
			"vehicle_number": demoVehicleNumber,
			"driver_name":    demoDriverName,
			"vehicle_type":   demoVehicleType,
			"phone":          demoPhone,
		}, &created)
		if err != nil {
			return fmt.Errorf("register demo vehicle: %w", err)
		}
		if status != http.StatusCreated || created.ID == "" || created.Status != "active" {
			return fmt.Errorf("unexpected vehicle registration response (HTTP %d)", status)
		}
		selectedVehicle = &vehicle{
			ID: created.ID, VehicleNumber: created.VehicleNumber,
			DriverName: demoDriverName, VehicleType: demoVehicleType,
			Phone: demoPhone, Status: created.Status,
		}
		fmt.Printf("Vehicle created: HTTP %d, %s (%s)\n", status, selectedVehicle.VehicleNumber, selectedVehicle.ID)
	}

	geofences, err := listGeofences(ctx, client)
	if err != nil {
		return err
	}
	var selectedGeofence *geofence
	for i := range geofences {
		if geofences[i].Name == demoGeofenceName {
			if selectedGeofence != nil {
				return fmt.Errorf("multiple geofences use demo name %q; refusing to choose one", demoGeofenceName)
			}
			selectedGeofence = &geofences[i]
		}
	}
	if selectedGeofence != nil {
		if selectedGeofence.Description != demoDescription ||
			selectedGeofence.Category != "delivery_zone" ||
			!samePolygon(selectedGeofence.Coordinates, demoPolygon) {
			return fmt.Errorf("geofence %q exists with different details; refusing to modify it", demoGeofenceName)
		}
		fmt.Printf("Geofence reused: %s (%s)\n", selectedGeofence.Name, selectedGeofence.ID)
	} else {
		var created struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		}
		status, err := client.request(ctx, http.MethodPost, "/geofences", nil, map[string]any{
			"name":        demoGeofenceName,
			"description": demoDescription,
			"coordinates": demoPolygon,
			"category":    "delivery_zone",
		}, &created)
		if err != nil {
			return fmt.Errorf("create demo geofence: %w", err)
		}
		if status != http.StatusCreated || created.ID == "" || created.Status != "active" {
			return fmt.Errorf("unexpected geofence creation response (HTTP %d)", status)
		}
		selectedGeofence = &geofence{
			ID: created.ID, Name: created.Name, Description: demoDescription,
			Coordinates: demoPolygon, Category: "delivery_zone",
		}
		fmt.Printf("Geofence created: HTTP %d, %s (%s)\n", status, selectedGeofence.Name, selectedGeofence.ID)
	}

	if err := ensureNoOtherGeofenceOverlap(geofences, selectedGeofence.ID); err != nil {
		return err
	}
	rules, err := ensureAlertRules(ctx, client, selectedVehicle.ID, selectedGeofence.ID)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		fmt.Printf("Active alert rule: %s (%s)\n", rule.ID, rule.EventType)
	}

	if *seedOnly {
		fmt.Println("Seed-only mode complete; no locations were reported.")
		return nil
	}
	return runWorkflow(ctx, client, selectedVehicle, selectedGeofence)
}

func newAPI(rawURL string) (*api, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("API base URL must be an HTTP(S) origin without credentials, query, or fragment")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("create API cookie jar: %w", err)
	}
	return &api{
		baseURL: parsed,
		client:  &http.Client{Timeout: 10 * time.Second, Jar: jar},
	}, nil
}

func (a *api) login(ctx context.Context, username, password string) error {
	var response struct {
		Status string `json:"status"`
	}
	status, err := a.request(ctx, http.MethodPost, "/auth/login", nil, map[string]string{
		"username": username,
		"password": password,
	}, &response)
	if err != nil {
		return err
	}
	if status != http.StatusOK || response.Status != "authenticated" {
		return fmt.Errorf("unexpected login response (HTTP %d)", status)
	}
	return nil
}

func (a *api) websocketCookies() http.Header {
	headers := make(http.Header)
	for _, cookie := range a.client.Jar.Cookies(a.baseURL) {
		headers.Add("Cookie", cookie.Name+"="+cookie.Value)
	}
	return headers
}

func (a *api) request(ctx context.Context, method, path string, query url.Values, body, result any) (int, error) {
	endpoint := *a.baseURL
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + path
	if query != nil {
		endpoint.RawQuery = query.Encode()
	}

	var requestBody io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, fmt.Errorf("encode %s request: %w", path, err)
		}
		requestBody = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), requestBody)
	if err != nil {
		return 0, fmt.Errorf("build %s request: %w", path, err)
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := a.client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return response.StatusCode, fmt.Errorf("%s %s returned HTTP %d: %s",
			method, path, response.StatusCode, strings.TrimSpace(string(message)))
	}
	if result != nil {
		if err := json.NewDecoder(response.Body).Decode(result); err != nil {
			return response.StatusCode, fmt.Errorf("decode %s response: %w", path, err)
		}
	}
	return response.StatusCode, nil
}

func listVehicles(ctx context.Context, client *api) ([]vehicle, error) {
	var response struct {
		Vehicles []vehicle `json:"vehicles"`
	}
	if _, err := client.request(ctx, http.MethodGet, "/vehicles", nil, nil, &response); err != nil {
		return nil, fmt.Errorf("list vehicles: %w", err)
	}
	return response.Vehicles, nil
}

func listGeofences(ctx context.Context, client *api) ([]geofence, error) {
	var response struct {
		Geofences []geofence `json:"geofences"`
	}
	if _, err := client.request(ctx, http.MethodGet, "/geofences", nil, nil, &response); err != nil {
		return nil, fmt.Errorf("list geofences: %w", err)
	}
	return response.Geofences, nil
}

func samePolygon(actual, expected []coordinate) bool {
	if len(actual) != len(expected) {
		return false
	}
	for i := range actual {
		if math.Abs(actual[i][0]-expected[i][0]) > 1e-8 ||
			math.Abs(actual[i][1]-expected[i][1]) > 1e-8 {
			return false
		}
	}
	return true
}

func ensureNoOtherGeofenceOverlap(geofences []geofence, demoGeofenceID string) error {
	for _, item := range geofences {
		if item.ID == demoGeofenceID {
			continue
		}
		if pointInPolygon(outsidePoint, item.Coordinates) || pointInPolygon(insidePoint, item.Coordinates) {
			return fmt.Errorf("planned demo route falls within another active geofence %q; refusing to generate unrelated transitions", item.Name)
		}
	}
	return nil
}

func pointInPolygon(point coordinate, polygon []coordinate) bool {
	if len(polygon) < 4 {
		return false
	}
	inside := false
	for i, j := 0, len(polygon)-1; i < len(polygon); j, i = i, i+1 {
		a, b := polygon[i], polygon[j]
		if (a[0] > point[0]) != (b[0] > point[0]) &&
			point[1] < (b[1]-a[1])*(point[0]-a[0])/(b[0]-a[0])+a[1] {
			inside = !inside
		}
	}
	return inside
}

func ensureAlertRules(ctx context.Context, client *api, vehicleID, geofenceID string) ([]alertRule, error) {
	query := url.Values{"geofence_id": {geofenceID}}
	rules, err := getAlertRules(ctx, client, query)
	if err != nil {
		return nil, err
	}
	entryCount := countCoverage(rules, geofenceID, vehicleID, "entry")
	exitCount := countCoverage(rules, geofenceID, vehicleID, "exit")
	if entryCount > 1 || exitCount > 1 {
		return nil, fmt.Errorf("multiple active rules cover the demo vehicle and geofence; refusing to create duplicate alerts")
	}

	missing := make([]string, 0, 2)
	if entryCount == 0 {
		missing = append(missing, "entry")
	}
	if exitCount == 0 {
		missing = append(missing, "exit")
	}
	if len(missing) == 2 {
		if inactiveRuleConflicts(rules, geofenceID, vehicleID, "both") {
			return nil, errors.New("an inactive demo alert rule conflicts with the required entry-and-exit rule; refusing to modify it")
		}
		if err := createAlertRule(ctx, client, vehicleID, geofenceID, "both"); err != nil {
			return nil, err
		}
	} else {
		for _, eventType := range missing {
			if inactiveRuleConflicts(rules, geofenceID, vehicleID, eventType) {
				return nil, fmt.Errorf("an inactive demo %s rule conflicts with the required rule; refusing to modify it", eventType)
			}
			if err := createAlertRule(ctx, client, vehicleID, geofenceID, eventType); err != nil {
				return nil, err
			}
		}
	}

	rules, err = getAlertRules(ctx, client, query)
	if err != nil {
		return nil, err
	}
	if countCoverage(rules, geofenceID, vehicleID, "entry") != 1 ||
		countCoverage(rules, geofenceID, vehicleID, "exit") != 1 {
		return nil, errors.New("GET /alerts did not return exactly one active rule for each demo transition")
	}
	matching := make([]alertRule, 0, 2)
	seen := make(map[string]bool)
	for _, rule := range rules {
		if rule.Status == "active" && rule.GeofenceID == geofenceID &&
			ruleCovers(rule, geofenceID, vehicleID, "entry") && !seen[rule.ID] {
			matching = append(matching, rule)
			seen[rule.ID] = true
		}
	}
	for _, rule := range rules {
		if rule.Status == "active" && rule.GeofenceID == geofenceID &&
			ruleCovers(rule, geofenceID, vehicleID, "exit") && !seen[rule.ID] {
			matching = append(matching, rule)
			seen[rule.ID] = true
		}
	}
	return matching, nil
}

func getAlertRules(ctx context.Context, client *api, query url.Values) ([]alertRule, error) {
	var response struct {
		Alerts []alertRule `json:"alerts"`
	}
	if _, err := client.request(ctx, http.MethodGet, "/alerts", query, nil, &response); err != nil {
		return nil, fmt.Errorf("list alert rules: %w", err)
	}
	return response.Alerts, nil
}

func countCoverage(rules []alertRule, geofenceID, vehicleID, eventType string) int {
	count := 0
	for _, rule := range rules {
		if rule.Status == "active" && ruleCovers(rule, geofenceID, vehicleID, eventType) {
			count++
		}
	}
	return count
}

func ruleCovers(rule alertRule, geofenceID, vehicleID, eventType string) bool {
	vehicleMatches := rule.VehicleID == nil || *rule.VehicleID == vehicleID
	typeMatches := rule.EventType == "both" || rule.EventType == eventType
	return rule.GeofenceID == geofenceID && vehicleMatches && typeMatches
}

func inactiveRuleConflicts(rules []alertRule, geofenceID, vehicleID, eventType string) bool {
	for _, rule := range rules {
		if rule.Status != "active" && rule.GeofenceID == geofenceID &&
			rule.VehicleID != nil && *rule.VehicleID == vehicleID &&
			(rule.EventType == eventType || rule.EventType == "both") {
			return true
		}
	}
	return false
}

func createAlertRule(ctx context.Context, client *api, vehicleID, geofenceID, eventType string) error {
	var created struct {
		ID        string `json:"alert_id"`
		Status    string `json:"status"`
		EventType string `json:"event_type"`
	}
	status, err := client.request(ctx, http.MethodPost, "/alerts/configure", nil, map[string]string{
		"vehicle_id":  vehicleID,
		"geofence_id": geofenceID,
		"event_type":  eventType,
	}, &created)
	if err != nil {
		return fmt.Errorf("configure %s alert rule: %w", eventType, err)
	}
	if status != http.StatusCreated || created.ID == "" || created.Status != "active" {
		return fmt.Errorf("unexpected %s alert rule response (HTTP %d)", eventType, status)
	}
	fmt.Printf("Alert rule created: HTTP %d, %s (%s)\n", status, created.EventType, created.ID)
	return nil
}

func runWorkflow(ctx context.Context, client *api, demoVehicle *vehicle, demoGeofence *geofence) error {
	location, err := getLocation(ctx, client, demoVehicle.ID)
	if err != nil {
		return err
	}
	for _, current := range location.CurrentGeofences {
		if current.GeofenceID != demoGeofence.ID {
			return fmt.Errorf("demo vehicle is currently inside another geofence (%s); refusing to alter its route state", current.GeofenceID)
		}
	}

	connection, response, err := dialWebSocket(ctx, client.baseURL, client.websocketCookies())
	if err != nil {
		return fmt.Errorf("connect WebSocket /ws/alerts: %w", err)
	}
	defer connection.Close()
	fmt.Printf("WebSocket /ws/alerts connected: HTTP %d\n", response.StatusCode)

	messages := make(chan websocketMessage, 32)
	readerContext, stopReader := context.WithCancel(context.Background())
	defer stopReader()
	go readWebSocket(readerContext, connection, messages)

	if containsGeofence(location.CurrentGeofences, demoGeofence.ID) {
		before, err := getHistory(ctx, client, demoVehicle.ID, demoGeofence.ID)
		if err != nil {
			return err
		}
		start := time.Now().UTC().Truncate(time.Microsecond)
		updated, status, err := postLocation(ctx, client, demoVehicle.ID, outsidePoint, start)
		if err != nil {
			return err
		}
		if !containsGeofenceUpdate(updated.CurrentGeofences, demoGeofence.ID, "outside") {
			return errors.New("normalizing the previous inside state did not report the vehicle outside the demo geofence")
		}
		if _, err := waitForEvent(messages, demoVehicle.ID, demoGeofence.ID, "exit", start, outsidePoint); err != nil {
			return fmt.Errorf("normalize previous demo state: %w", err)
		}
		if err := waitForHistoryCount(ctx, client, demoVehicle.ID, demoGeofence.ID, before.TotalCount+1); err != nil {
			return fmt.Errorf("verify state normalization history: %w", err)
		}
		if err := waitForNoEvent(messages, demoVehicle.ID, demoGeofence.ID, start, 1200*time.Millisecond); err != nil {
			return fmt.Errorf("check for duplicate normalization event: %w", err)
		}
		fmt.Printf("Prior inside state normalized outside: HTTP %d, one exit event\n", status)
	}

	baseline, err := getHistory(ctx, client, demoVehicle.ID, demoGeofence.ID)
	if err != nil {
		return err
	}
	firstLocation := location.CurrentLocation == nil
	initialTime := time.Now().UTC().Truncate(time.Microsecond)
	updated, status, err := postLocation(ctx, client, demoVehicle.ID, outsidePoint, initialTime)
	if err != nil {
		return err
	}
	if containsGeofenceUpdate(updated.CurrentGeofences, demoGeofence.ID, "inside") {
		return errors.New("outside baseline unexpectedly reports the vehicle inside the demo geofence")
	}
	fmt.Printf("Outside baseline: HTTP %d\n", status)
	if err := waitForNoEvent(messages, demoVehicle.ID, demoGeofence.ID, initialTime, 1500*time.Millisecond); err != nil {
		return fmt.Errorf("outside baseline generated an unexpected WebSocket event: %w", err)
	}
	afterInitial, err := getHistory(ctx, client, demoVehicle.ID, demoGeofence.ID)
	if err != nil {
		return err
	}
	if afterInitial.TotalCount != baseline.TotalCount {
		return fmt.Errorf("outside baseline changed violation count from %d to %d", baseline.TotalCount, afterInitial.TotalCount)
	}
	if firstLocation {
		fmt.Println("First-location initialization verified: no transition violation or alert")
	} else {
		fmt.Println("Existing vehicle state reused: outside baseline produced no transition violation or alert")
	}

	entryTime := time.Now().UTC().Truncate(time.Microsecond)
	entryUpdate, status, err := postLocation(ctx, client, demoVehicle.ID, insidePoint, entryTime)
	if err != nil {
		return err
	}
	if !containsGeofenceUpdate(entryUpdate.CurrentGeofences, demoGeofence.ID, "inside") {
		return errors.New("entry location response did not report the demo geofence as inside")
	}
	entry, err := waitForEvent(messages, demoVehicle.ID, demoGeofence.ID, "entry", entryTime, insidePoint)
	if err != nil {
		return fmt.Errorf("verify entry WebSocket event: %w", err)
	}
	if err := waitForHistoryCount(ctx, client, demoVehicle.ID, demoGeofence.ID, baseline.TotalCount+1); err != nil {
		return fmt.Errorf("verify entry violation history: %w", err)
	}
	fmt.Printf("Entry transition: HTTP %d, one violation, WebSocket event %s\n", status, entry.EventID)

	repeatTime := time.Now().UTC().Truncate(time.Microsecond)
	repeatUpdate, status, err := postLocation(ctx, client, demoVehicle.ID, insidePoint, repeatTime)
	if err != nil {
		return err
	}
	if !containsGeofenceUpdate(repeatUpdate.CurrentGeofences, demoGeofence.ID, "inside") {
		return errors.New("repeated inside location response did not report the demo geofence as inside")
	}
	fmt.Printf("Repeated inside location: HTTP %d\n", status)
	if err := waitForNoEvent(messages, demoVehicle.ID, demoGeofence.ID, repeatTime, 1500*time.Millisecond); err != nil {
		return fmt.Errorf("repeated inside location generated a duplicate event: %w", err)
	}
	afterRepeat, err := getHistory(ctx, client, demoVehicle.ID, demoGeofence.ID)
	if err != nil {
		return err
	}
	if afterRepeat.TotalCount != baseline.TotalCount+1 {
		return fmt.Errorf("repeated inside location changed violation count to %d; expected %d", afterRepeat.TotalCount, baseline.TotalCount+1)
	}

	exitTime := time.Now().UTC().Truncate(time.Microsecond)
	exitUpdate, status, err := postLocation(ctx, client, demoVehicle.ID, outsidePoint, exitTime)
	if err != nil {
		return err
	}
	if containsGeofenceUpdate(exitUpdate.CurrentGeofences, demoGeofence.ID, "inside") {
		return errors.New("exit location response still reports the demo geofence as inside")
	}
	exit, err := waitForEvent(messages, demoVehicle.ID, demoGeofence.ID, "exit", exitTime, outsidePoint)
	if err != nil {
		return fmt.Errorf("verify exit WebSocket event: %w", err)
	}
	if err := waitForHistoryCount(ctx, client, demoVehicle.ID, demoGeofence.ID, baseline.TotalCount+2); err != nil {
		return fmt.Errorf("verify exit violation history: %w", err)
	}
	if err := waitForNoEvent(messages, demoVehicle.ID, demoGeofence.ID, exitTime, 1500*time.Millisecond); err != nil {
		return fmt.Errorf("check for duplicate exit event: %w", err)
	}
	fmt.Printf("Exit transition: HTTP %d, one violation, WebSocket event %s\n", status, exit.EventID)

	finalHistory, err := getHistory(ctx, client, demoVehicle.ID, demoGeofence.ID)
	if err != nil {
		return err
	}
	if finalHistory.TotalCount != baseline.TotalCount+2 ||
		!hasViolation(finalHistory, demoGeofence.ID, "entry", entryTime) ||
		!hasViolation(finalHistory, demoGeofence.ID, "exit", exitTime) {
		return errors.New("GET /violations/history did not contain exactly the expected entry and exit transitions")
	}
	finalLocation, err := getLocation(ctx, client, demoVehicle.ID)
	if err != nil {
		return err
	}
	if finalLocation.CurrentLocation == nil ||
		math.Abs(finalLocation.CurrentLocation.Latitude-outsidePoint[0]) > 1e-8 ||
		math.Abs(finalLocation.CurrentLocation.Longitude-outsidePoint[1]) > 1e-8 ||
		containsGeofence(finalLocation.CurrentGeofences, demoGeofence.ID) {
		return errors.New("GET /vehicles/location did not return the final outside location")
	}
	finalRules, err := getAlertRules(ctx, client, url.Values{"geofence_id": {demoGeofence.ID}})
	if err != nil {
		return err
	}
	if countCoverage(finalRules, demoGeofence.ID, demoVehicle.ID, "entry") != 1 ||
		countCoverage(finalRules, demoGeofence.ID, demoVehicle.ID, "exit") != 1 {
		return errors.New("GET /alerts did not retain the active entry-and-exit demo rule")
	}

	fmt.Printf("Workflow verified: initial baseline %s; 2 new violations; 2 WebSocket events; %d configured alert rule(s)\n",
		map[bool]string{true: "first-location", false: "existing-state"}[firstLocation],
		len(uniqueRules(finalRules, demoVehicle.ID, demoGeofence.ID)))
	return nil
}

func getLocation(ctx context.Context, client *api, vehicleID string) (locationDetails, error) {
	var result locationDetails
	_, err := client.request(ctx, http.MethodGet, "/vehicles/location/"+url.PathEscape(vehicleID), nil, nil, &result)
	if err != nil {
		return locationDetails{}, fmt.Errorf("GET vehicle location: %w", err)
	}
	return result, nil
}

func postLocation(ctx context.Context, client *api, vehicleID string, point coordinate, timestamp time.Time) (locationUpdate, int, error) {
	var result locationUpdate
	status, err := client.request(ctx, http.MethodPost, "/vehicles/location", nil, map[string]any{
		"vehicle_id": vehicleID,
		"latitude":   point[0],
		"longitude":  point[1],
		"timestamp":  timestamp.Format(time.RFC3339Nano),
	}, &result)
	if err != nil {
		return locationUpdate{}, status, fmt.Errorf("POST vehicle location: %w", err)
	}
	return result, status, nil
}

func getHistory(ctx context.Context, client *api, vehicleID, geofenceID string) (violationHistory, error) {
	var result violationHistory
	query := url.Values{
		"vehicle_id":  {vehicleID},
		"geofence_id": {geofenceID},
		"limit":       {"500"},
	}
	if _, err := client.request(ctx, http.MethodGet, "/violations/history", query, nil, &result); err != nil {
		return violationHistory{}, fmt.Errorf("GET /violations/history: %w", err)
	}
	return result, nil
}

func waitForHistoryCount(ctx context.Context, client *api, vehicleID, geofenceID string, expected int) error {
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		history, err := getHistory(ctx, client, vehicleID, geofenceID)
		if err != nil {
			return err
		}
		if history.TotalCount == expected {
			return nil
		}
		if history.TotalCount > expected {
			return fmt.Errorf("received %d records; expected exactly %d", history.TotalCount, expected)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("timed out waiting for %d records; received %d", expected, history.TotalCount)
		case <-ticker.C:
		}
	}
}

func dialWebSocket(ctx context.Context, baseURL *url.URL, headers http.Header) (*websocket.Conn, *http.Response, error) {
	endpoint := *baseURL
	if endpoint.Scheme == "https" {
		endpoint.Scheme = "wss"
	} else {
		endpoint.Scheme = "ws"
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/ws/alerts"
	connection, response, err := websocket.DefaultDialer.DialContext(ctx, endpoint.String(), headers)
	if err != nil {
		return nil, response, err
	}
	return connection, response, nil
}

func readWebSocket(ctx context.Context, connection *websocket.Conn, messages chan<- websocketMessage) {
	for {
		_, payload, err := connection.ReadMessage()
		if err != nil {
			select {
			case messages <- websocketMessage{err: err}:
			case <-ctx.Done():
			}
			return
		}
		var event alertEvent
		if err := json.Unmarshal(payload, &event); err != nil {
			select {
			case messages <- websocketMessage{err: fmt.Errorf("decode WebSocket event: %w", err)}:
			case <-ctx.Done():
			}
			continue
		}
		select {
		case messages <- websocketMessage{event: event}:
		case <-ctx.Done():
			return
		}
	}
}

func waitForEvent(messages <-chan websocketMessage, vehicleID, geofenceID, eventType string, notBefore time.Time, point coordinate) (alertEvent, error) {
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case message := <-messages:
			if message.err != nil {
				return alertEvent{}, message.err
			}
			event := message.event
			if !matchesDemoEvent(event, vehicleID, geofenceID, notBefore) {
				continue
			}
			if event.EventType != eventType {
				return alertEvent{}, fmt.Errorf("received %s instead of %s for the demo route", event.EventType, eventType)
			}
			if event.EventID == "" ||
				math.Abs(event.Location.Latitude-point[0]) > 1e-8 ||
				math.Abs(event.Location.Longitude-point[1]) > 1e-8 {
				return alertEvent{}, errors.New("WebSocket event is missing its ID or expected transition location")
			}
			return event, nil
		case <-deadline.C:
			return alertEvent{}, fmt.Errorf("timed out waiting for %s WebSocket event", eventType)
		}
	}
}

func waitForNoEvent(messages <-chan websocketMessage, vehicleID, geofenceID string, notBefore time.Time, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	for {
		select {
		case message := <-messages:
			if message.err != nil {
				return message.err
			}
			if matchesDemoEvent(message.event, vehicleID, geofenceID, notBefore) {
				return fmt.Errorf("unexpected %s WebSocket event %s", message.event.EventType, message.event.EventID)
			}
		case <-timer.C:
			return nil
		}
	}
}

func matchesDemoEvent(event alertEvent, vehicleID, geofenceID string, notBefore time.Time) bool {
	return event.Vehicle.VehicleID == vehicleID &&
		event.Geofence.GeofenceID == geofenceID &&
		!event.Timestamp.Before(notBefore)
}

func containsGeofence(current []struct {
	GeofenceID string `json:"geofence_id"`
}, geofenceID string) bool {
	for _, item := range current {
		if item.GeofenceID == geofenceID {
			return true
		}
	}
	return false
}

func containsGeofenceUpdate(current []struct {
	GeofenceID string `json:"geofence_id"`
	Status     string `json:"status"`
}, geofenceID, status string) bool {
	for _, item := range current {
		if item.GeofenceID == geofenceID && item.Status == status {
			return true
		}
	}
	return false
}

func hasViolation(history violationHistory, geofenceID, eventType string, timestamp time.Time) bool {
	for _, item := range history.Violations {
		if item.GeofenceID == geofenceID && item.EventType == eventType && item.Timestamp.Equal(timestamp) {
			return true
		}
	}
	return false
}

func uniqueRules(rules []alertRule, vehicleID, geofenceID string) []alertRule {
	result := make([]alertRule, 0, len(rules))
	seen := make(map[string]bool)
	for _, rule := range rules {
		if rule.Status == "active" && rule.GeofenceID == geofenceID &&
			(rule.VehicleID == nil || *rule.VehicleID == vehicleID) && !seen[rule.ID] {
			result = append(result, rule)
			seen[rule.ID] = true
		}
	}
	return result
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
