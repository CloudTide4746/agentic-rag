package task

import (
	"context"
	"time"

	"teamflow/internal/infrastructure/faults"
)

const AssignedEventType = "task.assigned.v1"

type AssignedEvent struct {
	EventID       string    `json:"event_id"`
	Type          string    `json:"type"`
	SchemaVersion int       `json:"schema_version"`
	TaskID        uint      `json:"task_id"`
	ProjectID     uint      `json:"project_id"`
	TeamID        uint      `json:"team_id"`
	ActorID       uint      `json:"actor_id"`
	AssigneeID    uint      `json:"assignee_id"`
	OccurredAt    time.Time `json:"occurred_at"`
}

type AssignCommand struct {
	TaskID, ActorID, AssigneeID uint
	Version                     int
}

type AssignmentStore interface {
	AssignAndRecordEvent(context.Context, AssignCommand) (*Task, error)
}

type AssignmentService struct{ store AssignmentStore }

func NewAssignmentService(store AssignmentStore) *AssignmentService {
	return &AssignmentService{store: store}
}
func (s *AssignmentService) Assign(ctx context.Context, cmd AssignCommand) (*Task, error) {
	if cmd.ActorID == 0 {
		return nil, faults.ErrUnauthenticated
	}
	if cmd.TaskID == 0 || cmd.AssigneeID == 0 || cmd.Version < 0 {
		return nil, faults.ErrValidation
	}
	return s.store.AssignAndRecordEvent(ctx, cmd)
}
