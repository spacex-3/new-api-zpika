package model

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"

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
	q, err := filterAudience(q, audience)
	if err != nil {
		return nil, err
	}
	var contacts []UserMailContact
	err = q.Order("id ASC").Limit(10001).Find(&contacts).Error
	if err != nil {
		return nil, err
	}
	if len(contacts) > 10000 {
		return nil, errors.New("Email audience exceeds 10000 users; narrow the filters")
	}
	return contacts, nil
}

func filterAudience(q *gorm.DB, audience UserMailAudience) (*gorm.DB, error) {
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
	return q, nil
}

// DisableTargets is evaluated both for the preview and under a lock at execution.
func DisableTargets(db *gorm.DB, operator int, a UserMailAudience, lock bool) ([]int, string, error) {
	if operator <= 0 || (a.Mode != "selected" && a.Mode != "filtered") ||
		(a.Mode == "filtered" && strings.Trim(a.Keyword, " %_\t\n\r") == "" && a.Group == "" && a.Role == nil && a.Status == nil) {
		return nil, "", common.NewMessage("Invalid parameters")
	}
	q, err := filterAudience(db.Model(&User{}).Where("id <> ? AND role = ? AND status = ?", operator, common.RoleCommonUser, common.UserStatusEnabled), a)
	if err != nil {
		return nil, "", err
	}
	if lock {
		q = lockForUpdate(q)
	}
	var ids []int
	if err = q.Order("id ASC").Pluck("id", &ids).Error; err != nil {
		return nil, "", err
	}
	payload, err := common.Marshal([]any{operator, a, ids})
	if err != nil {
		return nil, "", err
	}
	return ids, fmt.Sprintf("%x", sha256.Sum256(payload)), nil
}

func DisableUsers(ctx context.Context, operator int, a UserMailAudience, digest string) ([]int, error) {
	var ids []int
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		targets, current, err := DisableTargets(tx, operator, a, true)
		if err != nil {
			return err
		}
		if current != digest || len(targets) == 0 {
			return common.NewMessage("The matching users changed. Preview again.")
		}
		for _, id := range targets {
			if _, err := IncrementUserAuthVersionWithTx(tx, id); err != nil {
				return err
			}
		}
		for start := 0; start < len(targets); start += 500 {
			chunk := targets[start:min(start+500, len(targets))]
			result := tx.Model(&User{}).Where("id IN ? AND role = ? AND status = ?", chunk, common.RoleCommonUser, common.UserStatusEnabled).Update("status", common.UserStatusDisabled)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != int64(len(chunk)) {
				return common.NewMessage("The matching users changed. Preview again.")
			}
		}
		ids = targets
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}
