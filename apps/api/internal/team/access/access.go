// Package access exposes team-owned database adapter capabilities.
package access

// This file is the team's public database adapter capability. Transaction
// handles stay between adapters; application services never receive them.
import (
	"context"

	"teamflow/internal/infrastructure/faults"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Access struct{}

// Lock serializes membership revocation and dependent business writes.
func (Access) Lock(tx *gorm.DB, teamID uint) error {
	var row struct{ ID uint }
	res := tx.Table("teams").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted_at IS NULL", teamID).Take(&row)
	if res.Error == gorm.ErrRecordNotFound {
		return faults.ErrNotFound
	}
	return res.Error
}

func (Access) RequireMembers(tx *gorm.DB, teamID uint, users ...uint) error {
	for _, id := range users {
		var row struct{ UserID uint }
		// A locking read observes permissions committed before our team lock.
		err := tx.Table("team_members").Clauses(clause.Locking{Strength: "SHARE"}).Where("team_id = ? AND user_id = ?", teamID, id).Take(&row).Error
		if err == gorm.ErrRecordNotFound {
			return faults.ErrForbidden
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (Access) VisibleScope(ctx context.Context, db *gorm.DB, userID uint) *gorm.DB {
	return db.WithContext(ctx).Table("teams").Select("teams.id").Joins("JOIN team_members ON team_members.team_id = teams.id").Where("team_members.user_id = ? AND teams.deleted_at IS NULL", userID)
}
