package model

import (
	"context"
	"errors"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// ChangeUserGroup changes only the group and authentication version. Permission
// is checked again under the row lock, not from a stale browser snapshot.
func ChangeUserGroup(ctx context.Context, id, operatorRole int, group string) (changed bool, err error) {
	err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).First(&user, id).Error; err != nil {
			return err
		}
		if operatorRole != common.RoleRootUser && operatorRole <= user.Role {
			return errors.New("No permission to update users of same or higher permission level")
		}
		if user.Group == group {
			return nil
		}
		if _, err := IncrementUserAuthVersionWithTx(tx, id); err != nil {
			return err
		}
		if err := tx.Model(&User{}).Where("id = ?", id).Update("group", group).Error; err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return false, err
	}
	if !changed {
		return false, PublishUserAuthCache(id)
	}
	if _, err = RevokeAllUserSessions(id, "admin_group_update"); err != nil {
		return true, err
	}
	return true, PublishUserAuthCache(id)
}

type UserMailAudience struct {
	Mode    string `json:"mode"`
	IDs     []int  `json:"ids"`
	Keyword string `json:"keyword"`
	Group   string `json:"group"`
	Status  *int   `json:"status"`
	Role    *int   `json:"role"`
}

type UserMailContact struct {
	ID    int    `json:"id"`
	Email string `json:"email"`
}

// SnapshotUserMailContacts bounds reads, excludes soft-deleted users, and never
// selects account credentials. The caller freezes these addresses before send.
func SnapshotUserMailContacts(ctx context.Context, audience UserMailAudience) ([]UserMailContact, error) {
	q := DB.WithContext(ctx).Model(&User{}).Select("id", "email")
	switch audience.Mode {
	case "selected":
		if len(audience.IDs) == 0 || len(audience.IDs) > 10000 {
			return nil, errors.New("Invalid parameters")
		}
		for _, id := range audience.IDs {
			if id <= 0 {
				return nil, errors.New("Invalid parameters")
			}
		}
		q = q.Where("id IN ?", audience.IDs)
	case "filtered":
		if len(audience.Keyword) > 128 || len(audience.Group) > 64 {
			return nil, errors.New("Invalid parameters")
		}
		if audience.Keyword != "" {
			like := "%" + audience.Keyword + "%"
			if id, err := strconv.Atoi(audience.Keyword); err == nil {
				q = q.Where("(id = ? OR username LIKE ? OR email LIKE ? OR display_name LIKE ?)", id, like, like, like)
			} else {
				q = q.Where("(username LIKE ? OR email LIKE ? OR display_name LIKE ?)", like, like, like)
			}
		}
		if audience.Group != "" {
			q = q.Where(map[string]any{"group": audience.Group})
		}
		if audience.Status != nil {
			q = q.Where("status = ?", *audience.Status)
		}
		if audience.Role != nil {
			q = q.Where("role = ?", *audience.Role)
		}
	case "all":
	default:
		return nil, errors.New("Invalid parameters")
	}
	var contacts []UserMailContact
	err := q.Order("id ASC").Limit(10001).Find(&contacts).Error
	if err != nil {
		return nil, err
	}
	if len(contacts) > 10000 {
		return nil, errors.New("Email audience exceeds 10000 users; narrow the filters")
	}
	return contacts, nil
}
