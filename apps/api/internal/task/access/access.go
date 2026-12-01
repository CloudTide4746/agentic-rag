// Package access exposes task-owned database visibility scopes.
package access

import (
	"context"

	projectaccess "teamflow/internal/project/access"

	"gorm.io/gorm"
)

type Access struct{ Projects projectaccess.Access }

func (a Access) VisibleResources(ctx context.Context, db *gorm.DB, userID uint) *gorm.DB {
	return db.WithContext(ctx).Table("tasks").Select("tasks.id, tasks.project_id, visible_projects.team_id").Joins("JOIN (?) AS visible_projects ON visible_projects.id = tasks.project_id", a.Projects.VisibleResources(ctx, db, userID)).Where("tasks.deleted_at IS NULL")
}
