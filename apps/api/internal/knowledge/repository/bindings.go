package repository

import (
	"context"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/knowledge"
)

type binding struct {
	PublicID    string `gorm:"primaryKey"`
	OwnerID     uint
	Name        string
	Description string
	AgentID     *uint64
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (binding) TableName() string { return "knowledge_base_bindings" }

type Repository struct{ db *gorm.DB }

func New(db *gorm.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, b knowledge.Base) error {
	err := r.db.WithContext(ctx).Create(&binding{PublicID: b.ID, OwnerID: b.OwnerID, Name: b.Name, Description: b.Description, Status: b.Status, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt}).Error
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return faults.ErrConflict
	}
	return err
}

func (r *Repository) Get(ctx context.Context, actor uint, id string) (knowledge.Base, error) {
	var row binding
	err := r.db.WithContext(ctx).Where("public_id = ? AND owner_id = ?", id, actor).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return knowledge.Base{}, faults.ErrNotFound
	}
	return convert(row), err
}

func (r *Repository) List(ctx context.Context, actor uint, page, size int) ([]knowledge.Base, int64, error) {
	q := r.db.WithContext(ctx).Model(&binding{}).Where("owner_id = ?", actor)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []binding
	if err := q.Order("created_at DESC, public_id ASC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	items := make([]knowledge.Base, 0, len(rows))
	for _, row := range rows {
		items = append(items, convert(row))
	}
	return items, total, nil
}

func (r *Repository) SetState(ctx context.Context, actor uint, id string, agentID uint64, status string) error {
	updates := map[string]any{"status": status, "updated_at": time.Now().UTC()}
	if agentID > 0 {
		updates["agent_id"] = agentID
	}
	q := r.db.WithContext(ctx).Model(&binding{}).Where("public_id = ? AND owner_id = ? AND status <> 'active'", id, actor).Updates(updates)
	if q.Error != nil {
		return q.Error
	}
	// Concurrent reconciliation may already have activated the same mapping.
	if q.RowsAffected == 0 {
		_, err := r.Get(ctx, actor, id)
		return err
	}
	return nil
}

func convert(row binding) knowledge.Base {
	b := knowledge.Base{ID: row.PublicID, OwnerID: row.OwnerID, Name: row.Name, Description: row.Description, Status: row.Status, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	if row.AgentID != nil {
		b.AgentID = *row.AgentID
	}
	return b
}
