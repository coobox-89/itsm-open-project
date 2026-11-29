package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/coobox-89/itsm-open-project/internal/auth"
)

type ctxKey struct{}

func withPrincipal(ctx context.Context, p auth.Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func principal(r *http.Request) auth.Principal {
	p, _ := r.Context().Value(ctxKey{}).(auth.Principal)
	return p
}

func tenantFrom(r *http.Request) string { return principal(r).TenantID }

// actor is the name written in the audit trail and on comments.
func actor(r *http.Request) string { return principal(r).Name }

// owns reports whether the requester of a ticket is the signed-in person.
func owns(p auth.Principal, requester string) bool {
	r := strings.TrimSpace(requester)
	return strings.EqualFold(r, p.Name) || strings.EqualFold(r, p.Email)
}
