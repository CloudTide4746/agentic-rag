package notification

import (
	"context"
	"errors"
	"strconv"
	"time"

	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/task"
)

var ErrInvalidEvent = errors.New("invalid notification event")

type Item struct {
	ID        string     `json:"id"`
	EventID   string     `json:"event_id"`
	Type      string     `json:"type"`
	Title     string     `json:"title"`
	TaskID    string     `json:"task_id"`
	ProjectID string     `json:"project_id"`
	TeamID    string     `json:"team_id"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}
type Page struct {
	Items    []Item `json:"items"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}
type Wakeup struct {
	UserID         uint `json:"user_id"`
	NotificationID uint `json:"notification_id"`
}

type Store interface {
	List(context.Context, uint, int, int) (Page, error)
	Unread(context.Context, uint) (int64, error)
	Get(context.Context, uint, uint) (*Item, error)
	MarkRead(context.Context, uint, []uint) error
	Consume(context.Context, task.AssignedEvent) (uint, error)
}
type Broadcaster interface {
	Publish(context.Context, Wakeup) error
}
type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

func (s *Service) List(ctx context.Context, user uint, page, size int) (Page, error) {
	if user == 0 {
		return Page{}, faults.ErrUnauthenticated
	}
	if page < 1 || page > 100000 || size < 1 || size > 100 {
		return Page{}, faults.ErrValidation
	}
	return s.store.List(ctx, user, page, size)
}
func (s *Service) Unread(ctx context.Context, user uint) (int64, error) {
	if user == 0 {
		return 0, faults.ErrUnauthenticated
	}
	return s.store.Unread(ctx, user)
}
func (s *Service) Get(ctx context.Context, user, id uint) (*Item, error) {
	if user == 0 {
		return nil, faults.ErrUnauthenticated
	}
	return s.store.Get(ctx, user, id)
}
func (s *Service) MarkRead(ctx context.Context, user uint, raw []string) error {
	if user == 0 {
		return faults.ErrUnauthenticated
	}
	if len(raw) == 0 || len(raw) > 100 {
		return faults.ErrValidation
	}
	ids := make([]uint, 0, len(raw))
	seen := map[uint]bool{}
	for _, text := range raw {
		id, err := strconv.ParseUint(text, 10, 64)
		if err != nil || id == 0 || uint64(uint(id)) != id || strconv.FormatUint(id, 10) != text || seen[uint(id)] {
			return faults.ErrValidation
		}
		seen[uint(id)] = true
		ids = append(ids, uint(id))
	}
	return s.store.MarkRead(ctx, user, ids)
}

// Consume only commits durable state. The transport ACKs after this returns;
// Redis wakeup is an independent best-effort step after commit.
func (s *Service) Consume(ctx context.Context, e task.AssignedEvent) (Wakeup, error) {
	if e.Type != task.AssignedEventType || e.SchemaVersion != 1 || len(e.EventID) < 16 || len(e.EventID) > 64 || e.TaskID == 0 || e.ProjectID == 0 || e.TeamID == 0 || e.ActorID == 0 || e.AssigneeID == 0 || e.ActorID == e.AssigneeID || e.OccurredAt.IsZero() || e.OccurredAt.After(time.Now().Add(time.Minute)) || e.OccurredAt.Before(time.Now().Add(-90*24*time.Hour)) {
		return Wakeup{}, ErrInvalidEvent
	}
	for _, c := range e.EventID {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return Wakeup{}, ErrInvalidEvent
		}
	}
	id, err := s.store.Consume(ctx, e)
	return Wakeup{UserID: e.AssigneeID, NotificationID: id}, err
}
