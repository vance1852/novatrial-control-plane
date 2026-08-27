package auth

import (
	"errors"
	"strings"
	"time"
)

type Role string

const (
	RoleTrialManager    Role = "trial_manager"
	RoleQualityReviewer Role = "quality_reviewer"
)

func (role Role) Valid() bool { return role == RoleTrialManager || role == RoleQualityReviewer }

type Principal struct {
	UserID    string
	Email     string
	Role      Role
	SessionID string
	ExpiresAt time.Time
}

func (principal Principal) Validate() error {
	if strings.TrimSpace(principal.UserID) == "" || strings.TrimSpace(principal.Email) == "" || strings.TrimSpace(principal.SessionID) == "" {
		return errors.New("principal identity is incomplete")
	}
	if !principal.Role.Valid() {
		return errors.New("principal role is invalid")
	}
	if principal.ExpiresAt.IsZero() {
		return errors.New("principal expiry is required")
	}
	return nil
}

func (principal Principal) HasRole(roles ...Role) bool {
	for _, role := range roles {
		if principal.Role == role {
			return true
		}
	}
	return false
}

type Session struct {
	Token     string
	Principal Principal
	CreatedAt time.Time
}
