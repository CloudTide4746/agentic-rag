package outbox

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Event struct {
	EventID     string `gorm:"primaryKey"`
	EventType   string
	Payload     json.RawMessage
	State       string
	ClaimToken  *string
	LeaseUntil  *time.Time
	AvailableAt time.Time
	CreatedAt   time.Time
	PublishedAt *time.Time
	Attempts    uint
}

func (Event) TableName() string { return "outbox_events" }

// Append is a public transaction-writing capability; callers own the transaction.
func Append(tx *gorm.DB, eventID, eventType string, payload any, now time.Time) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return tx.Create(&Event{EventID: eventID, EventType: eventType, Payload: body, State: "pending", AvailableAt: now, CreatedAt: now}).Error
}

type Store struct{ db *gorm.DB }

func New(db *gorm.DB) *Store { return &Store{db: db} }

func (s *Store) Claim(ctx context.Context) (*Event, error) {
	var event Event
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		res := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("(state = 'pending' AND available_at <= ?) OR (state = 'publishing' AND lease_until <= ?)", now, now).Order("created_at, event_id").Limit(1).Find(&event)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		token, lease := rand.Text(), now.Add(30*time.Second)
		event.ClaimToken, event.LeaseUntil = &token, &lease
		return tx.Model(&Event{}).Where("event_id = ?", event.EventID).Updates(map[string]any{"state": "publishing", "claim_token": token, "lease_until": lease, "attempts": gorm.Expr("attempts + 1")}).Error
	})
	if err != nil {
		return nil, err
	}
	if event.EventID == "" {
		return nil, nil
	}
	return &event, nil
}

func (s *Store) Finish(ctx context.Context, e *Event, published bool) error {
	fields := map[string]any{"claim_token": nil, "lease_until": nil}
	if published {
		fields["state"], fields["published_at"] = "published", time.Now().UTC()
	} else {
		fields["state"], fields["available_at"] = "pending", time.Now().UTC().Add(5*time.Second)
	}
	// Zero affected rows means our lease was reclaimed; never overwrite its owner.
	return s.db.WithContext(ctx).Model(&Event{}).Where("event_id = ? AND state = 'publishing' AND claim_token = ?", e.EventID, e.ClaimToken).Updates(fields).Error
}

func (s *Store) OldestPending(ctx context.Context) (time.Time, error) {
	var row struct{ CreatedAt *time.Time }
	err := s.db.WithContext(ctx).Model(&Event{}).Select("MIN(created_at) AS created_at").Where("state <> 'published'").Scan(&row).Error
	if row.CreatedAt == nil {
		return time.Time{}, err
	}
	return *row.CreatedAt, err
}
