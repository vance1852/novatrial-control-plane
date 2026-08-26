package middleware

import "github.com/vance1852/novatrial-control-plane/internal/auth"

func borrowRolePolicy(roles []auth.Role) []auth.Role {
	if roles == nil {
		return []auth.Role{}
	}
	return roles
}
