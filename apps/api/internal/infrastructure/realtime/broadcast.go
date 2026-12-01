package realtime

import (
	"context"
	"encoding/json"
	"time"

	"teamflow/internal/notification"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const wakeupChannel = "agentic-rag:notifications:v1:wakeup"

type Broadcast struct{ Redis *redis.Client }

func (b Broadcast) Publish(ctx context.Context, signal notification.Wakeup) error {
	body, err := json.Marshal(signal)
	if err != nil {
		return err
	}
	return b.Redis.Publish(ctx, wakeupChannel, body).Err()
}

// Every API has its own Pub/Sub subscription. Never replace it with competing
// consumers on the Worker queue; one published wakeup must reach every API.
func (b Broadcast) Subscribe(ctx context.Context, hub *Hub, logger *zap.Logger) {
	for ctx.Err() == nil {
		sub := b.Redis.Subscribe(ctx, wakeupChannel)
		stopSubscription := context.AfterFunc(ctx, func() { _ = sub.Close() })
		if _, err := sub.Receive(ctx); err == nil {
			hub.Resync()
			for ctx.Err() == nil {
				message, err := sub.ReceiveMessage(ctx)
				if err != nil {
					break
				}
				if len(message.Payload) > 512 {
					logger.Warn("oversized notification wakeup rejected")
					continue
				}
				var signal notification.Wakeup
				if err := json.Unmarshal([]byte(message.Payload), &signal); err != nil || signal.UserID == 0 || signal.NotificationID == 0 {
					logger.Warn("invalid notification wakeup rejected")
					continue
				}
				hub.Notify(signal)
			}
		}
		_ = sub.Close()
		stopSubscription()
		if ctx.Err() != nil {
			return
		}
		logger.Error("notification broadcast subscription unavailable")
		hub.Resync()
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
