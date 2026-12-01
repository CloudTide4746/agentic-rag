package platform

import (
	"context"
	"time"

	"teamflow/internal/infrastructure/config"
	"teamflow/internal/infrastructure/messaging"
	"teamflow/internal/infrastructure/outbox"
	"teamflow/internal/infrastructure/realtime"
	"teamflow/internal/notification"
	notificationrepo "teamflow/internal/notification/repository"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type Worker struct {
	Relay   func(context.Context)
	Consume func(context.Context)
	Close   func()
}

func NewWorker(ctx context.Context, cfg config.Config, logger *zap.Logger) (*Worker, error) {
	db, err := openDatabase(ctx, cfg.Database.DSN)
	if err != nil {
		return nil, err
	}
	sql, err := db.DB()
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr, Password: cfg.Redis.Password, DB: cfg.Redis.DB, DialTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second, ContextTimeoutEnabled: true})
	store, app, broadcast := outbox.New(db), notification.New(notificationrepo.New(db)), realtime.Broadcast{Redis: client}
	return &Worker{
		Relay:   func(ctx context.Context) { messaging.RunRelay(ctx, cfg.Messaging.URL, store, logger) },
		Consume: func(ctx context.Context) { messaging.RunConsumer(ctx, cfg.Messaging.URL, app, broadcast, logger) },
		Close: func() {
			if err := client.Close(); err != nil {
				logger.Warn("close worker Redis")
			}
			if err := sql.Close(); err != nil {
				logger.Warn("close worker SQL")
			}
		},
	}, nil
}
