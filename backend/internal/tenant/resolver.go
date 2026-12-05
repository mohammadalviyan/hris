package tenant

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/tenant/tenantdb"
)

// SlugFromHost extracts the tenant slug from a Host header value for
// baseDomain: "nusantara.localhost:5173" with base "localhost" gives
// "nusantara". The port, letter case and a trailing dot are ignored. It
// returns false for the bare base domain, nested subdomains, other domains,
// IP addresses and labels that are not valid slugs.
func SlugFromHost(host, baseDomain string) (string, bool) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	baseDomain = strings.TrimSuffix(strings.ToLower(baseDomain), ".")
	if baseDomain == "" {
		return "", false
	}

	slug, ok := strings.CutSuffix(host, "."+baseDomain)
	if !ok || slug == "" || strings.Contains(slug, ".") || !slugPattern.MatchString(slug) {
		return "", false
	}
	return slug, true
}

// Resolver finds active tenants by slug in the platform table tenants. The
// application role may read that table without a tenant session, so the
// lookup runs before any tenant transaction.
type Resolver struct {
	q *tenantdb.Queries
}

// NewResolver returns a resolver that queries db (the hris_app pool).
func NewResolver(db tenantdb.DBTX) *Resolver {
	return &Resolver{q: tenantdb.New(db)}
}

// Resolve returns the active tenant with slug, or ErrNotFound. A suspended
// tenant is not found, so its subdomain answers like an unknown one.
func (r *Resolver) Resolve(ctx context.Context, slug string) (Tenant, error) {
	row, err := r.q.GetTenantBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, ErrNotFound
	}
	if err != nil {
		return Tenant{}, fmt.Errorf("resolve tenant %q: %w", slug, err)
	}
	if row.Status != StatusActive {
		return Tenant{}, ErrNotFound
	}
	return Tenant(row), nil
}
