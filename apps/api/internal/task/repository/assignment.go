package repository

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/infrastructure/outbox"
	projectaccess "teamflow/internal/project/access"
	"teamflow/internal/task"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *TaskRepository) AssignAndRecordEvent(ctx context.Context, cmd task.AssignCommand) (*task.Task, error) {
	var row taskRecord
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Discover the parent before locking in the documented team/project/task order.
		if err := tx.First(&row, cmd.TaskID).Error; err != nil {
			return err
		}
		pid := row.ProjectID
		teamID, err := (projectaccess.Access{}).AuthorizeAssignment(tx, pid, cmd.ActorID, cmd.AssigneeID)
		if err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, cmd.TaskID).Error; err != nil {
			return err
		}
		if row.ProjectID != pid || row.Version != cmd.Version {
			return faults.ErrConflict
		}
		if row.AssigneeID != nil && *row.AssigneeID == cmd.AssigneeID {
			return nil
		}
		row.AssigneeID = &cmd.AssigneeID
		row.Version++
		row.UpdatedAt = time.Now().UTC()
		if err := tx.Model(&row).Updates(map[string]any{"assignee_id": cmd.AssigneeID, "version": row.Version, "updated_at": row.UpdatedAt}).Error; err != nil {
			return err
		}
		if cmd.ActorID == cmd.AssigneeID {
			return nil
		}
		e := task.AssignedEvent{EventID: rand.Text(), Type: task.AssignedEventType, SchemaVersion: 1, TaskID: row.ID, ProjectID: row.ProjectID, TeamID: teamID, ActorID: cmd.ActorID, AssigneeID: cmd.AssigneeID, OccurredAt: row.UpdatedAt}
		return outbox.Append(tx, e.EventID, e.Type, e, e.OccurredAt)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, faults.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return toTask(&row), nil
}
