package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/notification"
	"teamflow/internal/task"
	taskaccess "teamflow/internal/task/access"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const consumerName = "notification.task-assigned.v1"

type record struct {
	ID                        uint `gorm:"primaryKey"`
	EventID                   string
	RecipientID               uint
	Channel                   string
	TaskID, ProjectID, TeamID uint
	CreatedAt                 time.Time
	ReadAt                    *time.Time
}

func (record) TableName() string { return "notifications" }

type processed struct {
	ConsumerName string `gorm:"primaryKey"`
	EventID      string `gorm:"primaryKey"`
	ProcessedAt  time.Time
}

func (processed) TableName() string { return "processed_messages" }

type Store struct {
	db    *gorm.DB
	tasks taskaccess.Access
}

func New(db *gorm.DB) *Store { return &Store{db: db} }

func (s *Store) visible(ctx context.Context, db *gorm.DB, user uint) *gorm.DB {
	return db.WithContext(ctx).Model(&record{}).Where("recipient_id = ? AND (task_id, project_id, team_id) IN (?)", user, s.tasks.VisibleResources(ctx, db, user))
}
func (s *Store) List(ctx context.Context, user uint, page, size int) (notification.Page, error) {
	result := notification.Page{Items: []notification.Item{}, Page: page, PageSize: size}
	// Count and page share one consistent database snapshot, including scope.
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.visible(ctx, tx, user).Count(&result.Total).Error; err != nil {
			return err
		}
		var rows []record
		if err := s.visible(ctx, tx, user).Order("created_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			result.Items = append(result.Items, *display(r))
		}
		return nil
	})
	return result, available(err)
}
func (s *Store) Unread(ctx context.Context, user uint) (int64, error) {
	var count int64
	err := s.visible(ctx, s.db, user).Where("read_at IS NULL").Count(&count).Error
	return count, available(err)
}
func (s *Store) Get(ctx context.Context, user, id uint) (*notification.Item, error) {
	var row record
	err := s.visible(ctx, s.db, user).Where("notifications.id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, faults.ErrNotFound
	}
	if err != nil {
		return nil, available(err)
	}
	return display(row), nil
}
func (s *Store) MarkRead(ctx context.Context, user uint, ids []uint) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []record
		if err := s.visible(ctx, tx, user).Where("notifications.id IN ?", ids).Order("notifications.id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return faults.ErrNotFound
		}
		return tx.Model(&record{}).Where("recipient_id = ? AND id IN ? AND read_at IS NULL", user, ids).Update("read_at", time.Now().UTC()).Error
	})
	if errors.Is(err, faults.ErrNotFound) {
		return err
	}
	return available(err)
}
func (s *Store) Consume(ctx context.Context, e task.AssignedEvent) (uint, error) {
	var row record
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		p := processed{ConsumerName: consumerName, EventID: e.EventID, ProcessedAt: time.Now().UTC()}
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		row = record{EventID: e.EventID, RecipientID: e.AssigneeID, Channel: "in_app", TaskID: e.TaskID, ProjectID: e.ProjectID, TeamID: e.TeamID, CreatedAt: e.OccurredAt.UTC()}
		return tx.Create(&row).Error
	})
	// Read the original only after rolling back the duplicate transaction.
	// This also works when the DSN enables clientFoundRows.
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		err = s.db.WithContext(ctx).Where("event_id = ? AND recipient_id = ? AND channel = 'in_app'", e.EventID, e.AssigneeID).Take(&row).Error
	}
	return row.ID, err
}
func display(r record) *notification.Item {
	var read *time.Time
	if r.ReadAt != nil {
		t := r.ReadAt.UTC()
		read = &t
	}
	return &notification.Item{ID: strconv.FormatUint(uint64(r.ID), 10), EventID: r.EventID, Type: task.AssignedEventType, Title: "任务曾分配给你", TaskID: strconv.FormatUint(uint64(r.TaskID), 10), ProjectID: strconv.FormatUint(uint64(r.ProjectID), 10), TeamID: strconv.FormatUint(uint64(r.TeamID), 10), CreatedAt: r.CreatedAt.UTC(), ReadAt: read}
}
func available(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("notification storage: %w: %w", faults.ErrNotificationUnavailable, err)
}
