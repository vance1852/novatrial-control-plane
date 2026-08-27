package middleware

import "github.com/vance1852/novatrial-control-plane/internal/auth"

// ownRolePolicy copies the supplied roles so the middleware owns an isolated,
// immutable snapshot. Callers may continue to mutate their own slice after
// wiring routes; such changes must not alter the authorization of routes that
// are already mounted.
func ownRolePolicy(roles []auth.Role) []auth.Role {
	policy := make([]auth.Role, len(roles))
	copy(policy, roles)
	return policy
}
