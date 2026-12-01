// Package access exposes project-owned database adapter capabilities.
package access

import (
	"context"

	"teamflow/internal/infrastructure/faults"
	teamaccess "teamflow/internal/team/access"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Access is the public database coordination/scope capability for projects.
type Access struct{ Teams teamaccess.Access }

func (a Access) Lock(tx *gorm.DB, projectID uint) (uint, error) {
	var row struct{ ID, TeamID uint }
	err := tx.Table("projects").Where("id = ? AND deleted_at IS NULL", projectID).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return 0, faults.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	teamID := row.TeamID
	if err := a.Teams.Lock(tx, teamID); err != nil {
		return 0, err
	}
	err = tx.Table("projects").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted_at IS NULL", projectID).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return 0, faults.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if row.TeamID != teamID {
		return 0, faults.ErrConflict
	}
	return teamID, nil
}

func (a Access) AuthorizeAssignment(tx *gorm.DB, projectID, actorID, assigneeID uint) (uint, error) {
	teamID, err := a.Lock(tx, projectID)
	if err != nil {
		return 0, err
	}
	if err := a.Teams.RequireMembers(tx, teamID, actorID, assigneeID); err != nil {
		return 0, err
	}
	for _, id := range []uint{actorID, assigneeID} {
		var row struct{ Role string }
		err := tx.Table("project_members").Clauses(clause.Locking{Strength: "SHARE"}).Where("project_id = ? AND user_id = ?", projectID, id).Take(&row).Error
		if err == gorm.ErrRecordNotFound {
			return 0, faults.ErrForbidden
		}
		if err != nil {
			return 0, err
		}
		if id == actorID && row.Role != "owner" && row.Role != "admin" {
			return 0, faults.ErrForbidden
		}
	}
	return teamID, nil
}

func (a Access) VisibleScope(ctx context.Context, db *gorm.DB, userID uint) *gorm.DB {
	return db.WithContext(ctx).Table("projects").Select("projects.id").Joins("JOIN project_members ON project_members.project_id = projects.id").Where("project_members.user_id = ? AND projects.deleted_at IS NULL AND projects.team_id IN (?)", userID, a.Teams.VisibleScope(ctx, db, userID))
}

// VisibleResources publishes only authorized references, never private models.
func (a Access) VisibleResources(ctx context.Context, db *gorm.DB, userID uint) *gorm.DB {
	return a.VisibleScope(ctx, db, userID).Select("projects.id, projects.team_id")
}
