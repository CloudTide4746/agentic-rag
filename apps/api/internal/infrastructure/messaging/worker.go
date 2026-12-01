package messaging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"teamflow/internal/infrastructure/outbox"
	"teamflow/internal/notification"
	"teamflow/internal/task"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
)

func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
func RunRelay(ctx context.Context, url string, store *outbox.Store, logger *zap.Logger) {
	publisher := NewPublisher(url)
	defer publisher.Close()
	nextHealth := time.Time{}
	for ctx.Err() == nil {
		if time.Now().After(nextHealth) {
			healthCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			oldest, err := store.OldestPending(healthCtx)
			cancel()
			if err != nil {
				logger.Error("outbox health unavailable")
			} else if !oldest.IsZero() && time.Since(oldest) > 60*time.Second {
				logger.Warn("oldest pending outbox exceeds budget", zap.Duration("age", time.Since(oldest)))
			}
			nextHealth = time.Now().Add(30 * time.Second)
		}
		claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		event, err := store.Claim(claimCtx)
		cancel()
		if err != nil {
			logger.Error("outbox claim unavailable")
			if !pause(ctx, 2*time.Second) {
				return
			}
			continue
		}
		if event == nil {
			if !pause(ctx, 250*time.Millisecond) {
				return
			}
			continue
		}
		err = publisher.PublishEvent(ctx, event.EventID, event.Payload)
		if err != nil {
			logger.Warn("outbox publish will retry", zap.String("event_id", event.EventID))
		}
		finishCtx, finishCancel := context.WithTimeout(ctx, 5*time.Second)
		finishErr := store.Finish(finishCtx, event, err == nil)
		finishCancel()
		if finishErr != nil {
			logger.Error("outbox lease result unavailable", zap.String("event_id", event.EventID))
		}
	}
}

func RunConsumer(ctx context.Context, url string, app *notification.Service, broadcast notification.Broadcaster, logger *zap.Logger) {
	publisher := NewPublisher(url)
	defer publisher.Close()
	for ctx.Err() == nil {
		err := consume(ctx, url, func(count int) {
			if count > 0 {
				logger.Error("notification parking requires manual handling", zap.Int("messages", count))
			}
		}, func(ctx context.Context, d amqp.Delivery) error {
			var event task.AssignedEvent
			permanent := len(d.Body) > 16<<10 || d.ContentType != "application/json" || d.Type != routingKey
			attempt := 0
			if raw, ok := d.Headers["attempt"]; ok {
				value, valid := raw.(int32)
				if !valid || value < 0 || value > 3 {
					permanent = true
				} else {
					attempt = int(value)
				}
			}
			if !permanent {
				decoder := json.NewDecoder(bytes.NewReader(d.Body))
				decoder.DisallowUnknownFields()
				if err := decoder.Decode(&event); err != nil {
					permanent = true
				} else {
					var extra any
					permanent = decoder.Decode(&extra) != io.EOF || event.EventID != d.MessageId
				}
			}
			var signal notification.Wakeup
			var processErr error
			if !permanent {
				processCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				signal, processErr = app.Consume(processCtx, event)
				cancel()
				permanent = errors.Is(processErr, notification.ErrInvalidEvent)
			}
			if !permanent && processErr == nil {
				wakeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				if err := broadcast.Publish(wakeCtx, signal); err != nil {
					logger.Warn("notification broadcast unavailable", zap.String("event_id", event.EventID))
				}
				cancel()
				return d.Ack(false)
			}
			ex, key, next := retryTarget(attempt, permanent)
			if err := publisher.Publish(ctx, ex, key, d.MessageId, d.Body, next); err != nil {
				return err
			}
			if ex == parking {
				logger.Error("notification parked", zap.String("event_id", d.MessageId))
			} else {
				logger.Warn("notification retry scheduled", zap.String("event_id", d.MessageId), zap.Int("attempt", next))
			}
			return d.Ack(false)
		})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			logger.Error("notification consumer unavailable")
		}
		publisher.Close()
		if !pause(ctx, 2*time.Second) {
			return
		}
	}
}
