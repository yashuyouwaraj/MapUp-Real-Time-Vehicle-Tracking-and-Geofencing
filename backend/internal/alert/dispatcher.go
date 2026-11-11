package alert

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/websocket"
)

const pendingAlertBatchSize = 100
const maximumRetryInterval = 30 * time.Second

type PendingAlertRepository interface {
	ListPendingAlerts(ctx context.Context, limit int) ([]models.PendingAlert, error)
	MarkAlertDelivered(ctx context.Context, alertID string) error
}

type AlertBroadcaster interface {
	Broadcast(ctx context.Context, payload []byte) error
	Connected() <-chan struct{}
}

type Dispatcher struct {
	repository  PendingAlertRepository
	broadcaster AlertBroadcaster
	logger      *slog.Logger
	interval    time.Duration
	wake        chan struct{}
}

func NewDispatcher(
	repository PendingAlertRepository,
	broadcaster AlertBroadcaster,
	logger *slog.Logger,
	interval time.Duration,
) *Dispatcher {
	if interval <= 0 {
		interval = time.Second
	}
	return &Dispatcher{
		repository:  repository,
		broadcaster: broadcaster,
		logger:      logger,
		interval:    interval,
		wake:        make(chan struct{}, 1),
	}
}

func (d *Dispatcher) Notify() {
	select {
	case d.wake <- struct{}{}:
	default:
		// Alert rows are durable; the wakeup is only a coalesced hint to poll sooner.
	}
}

func (d *Dispatcher) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	retryInterval := d.interval
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.wake:
		case <-d.broadcaster.Connected():
		case <-timer.C:
		}
		if err := ctx.Err(); err != nil {
			return
		}
		if err := d.dispatchPending(ctx); err != nil && !errors.Is(err, context.Canceled) {
			d.logger.Error("dispatch persisted alerts failed", "error", err)
			resetTimer(timer, retryInterval)
			retryInterval = nextRetryInterval(retryInterval)
		} else {
			retryInterval = d.interval
			resetTimer(timer, d.interval)
		}
	}
}

func resetTimer(timer *time.Timer, delay time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(delay)
}

func nextRetryInterval(current time.Duration) time.Duration {
	if current >= maximumRetryInterval/2 {
		return maximumRetryInterval
	}
	return current * 2
}

func (d *Dispatcher) dispatchPending(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		alerts, err := d.repository.ListPendingAlerts(ctx, pendingAlertBatchSize)
		if err != nil {
			return err
		}
		if len(alerts) == 0 {
			return nil
		}
		for _, persisted := range alerts {
			if err := d.broadcaster.Broadcast(ctx, persisted.Payload); err != nil {
				if errors.Is(err, websocket.ErrNoConnectedClients) {
					return nil
				}
				return err
			}
			if err := d.repository.MarkAlertDelivered(ctx, persisted.ID); err != nil {
				return err
			}
		}
	}
}
