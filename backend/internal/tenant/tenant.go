// Package tenant resolves the tenant of a request from its subdomain and
// provisions new tenants (hrisctl tenant create).
//
// Each tenant is served at {slug}.<base domain> (development:
// {slug}.localhost). Middleware reads the Host header, looks the slug up in
// the platform table tenants, and puts the Tenant in the request context
// before any other query runs; handlers then open their transactions with
// platform.InTenantTx so Row Level Security limits every query to that
// tenant.
package tenant

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

// Tenant statuses (tenants.status).
const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
)

// Errors callers may branch on.
var (
	// ErrNotFound means no active tenant has the slug.
	ErrNotFound = errors.New("tenant not found")
	// ErrInvalidSlug means the slug cannot be a subdomain label or is
	// reserved.
	ErrInvalidSlug = errors.New("invalid tenant slug")
)

// Tenant is a row of the platform table tenants.
type Tenant struct {
	ID              uuid.UUID
	Slug            string
	Name            string
	Status          string
	TimezoneDefault string
}

// Session returns the transaction session of t for userID (uuid.Nil when
// nobody is signed in).
func (t Tenant) Session(userID uuid.UUID) platform.TenantSession {
	return platform.TenantSession{TenantID: t.ID, UserID: userID}
}

// slugPattern is one DNS label: lower-case letters, digits and inner
// hyphens, 1 to 63 characters. The tenants table has the same check.
var slugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// reservedSlugs are subdomains kept for the platform itself.
var reservedSlugs = map[string]bool{
	"admin": true, "api": true, "app": true, "assets": true, "cdn": true,
	"docs": true, "help": true, "mail": true, "static": true, "status": true,
	"support": true, "www": true,
}

// ValidateSlug reports whether slug can be used for a new tenant.
func ValidateSlug(slug string) error {
	if !slugPattern.MatchString(slug) {
		return fmt.Errorf("%w %q: use 1-63 lower-case letters, digits or inner hyphens", ErrInvalidSlug, slug)
	}
	if reservedSlugs[slug] {
		return fmt.Errorf("%w %q: reserved for the platform", ErrInvalidSlug, slug)
	}
	return nil
}

type contextKey struct{}

// WithTenant returns a copy of ctx that carries t.
func WithTenant(ctx context.Context, t Tenant) context.Context {
	return context.WithValue(ctx, contextKey{}, t)
}

// FromContext returns the tenant Middleware resolved for the request.
func FromContext(ctx context.Context) (Tenant, bool) {
	t, ok := ctx.Value(contextKey{}).(Tenant)
	return t, ok
}
