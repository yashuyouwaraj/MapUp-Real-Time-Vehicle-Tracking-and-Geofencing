package alert

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/websocket"
)

type fakePendingRepository struct {
	mu        sync.Mutex
	pending   []models.PendingAlert
	delivered []string
}

func (r *fakePendingRepository) ListPendingAlerts(context.Context, int) ([]models.PendingAlert, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]models.PendingAlert(nil), r.pending...), nil
}

func (r *fakePendingRepository) MarkAlertDelivered(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.delivered = append(r.delivered, id)
	for i := range r.pending {
		if r.pending[i].ID == id {
			r.pending = append(r.pending[:i], r.pending[i+1:]...)
			break
		}
	}
	return nil
}

type fakeBroadcaster struct {
	connected chan struct{}
	err       error
	payloads  [][]byte
}

func (b *fakeBroadcaster) Broadcast(_ context.Context, payload []byte) error {
	b.payloads = append(b.payloads, append([]byte(nil), payload...))
	return b.err
}

func (b *fakeBroadcaster) Connected() <-chan struct{} {
	return b.connected
}

func newTestDispatcher(repo PendingAlertRepository, broadcaster AlertBroadcaster) *Dispatcher {
	return NewDispatcher(repo, broadcaster, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Hour)
}

func TestDispatcherMarksOnlySuccessfullyWrittenAlertsDelivered(t *testing.T) {
	repository := &fakePendingRepository{pending: []models.PendingAlert{{ID: "alert_1", Payload: []byte(`{"event_id":"alert_1"}`)}}}
	broadcaster := &fakeBroadcaster{
		connected: make(chan struct{}, 1),
		err:       websocket.ErrNoConnectedClients,
	}
	dispatcher := newTestDispatcher(repository, broadcaster)

	if err := dispatcher.dispatchPending(context.Background()); err != nil {
		t.Fatalf("no-client broadcast should wait for a connection: %v", err)
	}
	if len(repository.delivered) != 0 || len(repository.pending) != 1 {
		t.Fatalf("no-client attempt changed durable alert state: delivered=%v pending=%v",
			repository.delivered, repository.pending)
	}

	broadcaster.err = nil
	if err := dispatcher.dispatchPending(context.Background()); err != nil {
		t.Fatalf("dispatch after client connects: %v", err)
	}
	if len(repository.delivered) != 1 || repository.delivered[0] != "alert_1" || len(repository.pending) != 0 {
		t.Fatalf("successful dispatch did not mark alert: delivered=%v pending=%v",
			repository.delivered, repository.pending)
	}
}

func TestDispatcherLeavesAlertPendingOnBackpressureForRetry(t *testing.T) {
	repository := &fakePendingRepository{pending: []models.PendingAlert{{ID: "alert_retry", Payload: []byte(`{"event_id":"alert_retry"}`)}}}
	broadcaster := &fakeBroadcaster{
		connected: make(chan struct{}, 1),
		err:       websocket.ErrSlowClient,
	}
	dispatcher := newTestDispatcher(repository, broadcaster)

	if err := dispatcher.dispatchPending(context.Background()); !errors.Is(err, websocket.ErrSlowClient) {
		t.Fatalf("dispatch error = %v, want ErrSlowClient", err)
	}
	if len(repository.delivered) != 0 || len(repository.pending) != 1 {
		t.Fatalf("backpressure discarded pending alert: delivered=%v pending=%v",
			repository.delivered, repository.pending)
	}

	broadcaster.err = nil
	if err := dispatcher.dispatchPending(context.Background()); err != nil {
		t.Fatalf("retry pending alert: %v", err)
	}
	if len(repository.delivered) != 1 {
		t.Fatalf("retry delivery marks = %v, want alert_retry", repository.delivered)
	}
}

func TestDispatcherWakeupIsBoundedAndCoalesced(t *testing.T) {
	dispatcher := newTestDispatcher(&fakePendingRepository{}, &fakeBroadcaster{connected: make(chan struct{}, 1)})
	for i := 0; i < 10; i++ {
		dispatcher.Notify()
	}
	if got := len(dispatcher.wake); got != 1 {
		t.Fatalf("wakeup queue length = %d, want bounded single notification", got)
	}
}

func TestDispatcherRetryIntervalIsBounded(t *testing.T) {
	tests := []struct {
		current time.Duration
		want    time.Duration
	}{
		{current: time.Second, want: 2 * time.Second},
		{current: 16 * time.Second, want: maximumRetryInterval},
		{current: maximumRetryInterval, want: maximumRetryInterval},
	}
	for _, test := range tests {
		if got := nextRetryInterval(test.current); got != test.want {
			t.Errorf("nextRetryInterval(%s) = %s, want %s", test.current, got, test.want)
		}
	}
}
