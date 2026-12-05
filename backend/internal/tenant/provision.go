package tenant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/tenant/tenantdb"
)

// Role codes (roles.code). Every tenant gets all of them on creation.
const (
	RoleSuperAdmin   = "super_admin"
	RoleHRAdmin      = "hr_admin"
	RolePayrollAdmin = "payroll_admin"
	RoleEmployee     = "employee"
)

// DefaultRoles are the roles created with a tenant, with their UI names.
var DefaultRoles = []struct{ Code, Name string }{
	{RoleSuperAdmin, "Super Admin"},
	{RoleHRAdmin, "HR Admin"},
	{RolePayrollAdmin, "Payroll Admin"},
	{RoleEmployee, "Karyawan"},
}

// Token kinds (user_tokens.kind).
const tokenKindInvite = "invite"

// Audit actions written by Create.
const (
	ActionTenantCreate = "tenant.create"
	ActionUserInvite   = "user.invite"
)

// InviteTTL is how long an invitation link stays valid.
const InviteTTL = 7 * 24 * time.Hour

// InvitePath is the web app route that accepts an invitation. The token
// travels in the fragment so it never reaches server or proxy logs.
const InvitePath = "/undangan"

// Errors callers may branch on.
var (
	// ErrSlugTaken means another tenant already uses the slug.
	ErrSlugTaken = errors.New("tenant slug is already taken")
	// ErrInvalidInput means a CreateParams field is empty or malformed.
	ErrInvalidInput = errors.New("invalid tenant input")
)

// CreateParams are the inputs of Create.
type CreateParams struct {
	Slug       string
	Name       string
	AdminEmail string
}

// Created describes a new tenant. AdminEmail is the address as stored
// (trimmed, lower-cased). InviteToken is the only copy of the plaintext
// token; the database keeps its SHA-256.
type Created struct {
	Tenant          Tenant
	AdminUserID     uuid.UUID
	AdminEmail      string
	InviteToken     string
	InviteExpiresAt time.Time
}

// Create provisions a tenant in one transaction: the tenants row, its first
// data key, the default roles, the first Super Admin (status invited,
// without an employee record) with an invitation token, and audit entries.
// db must connect as the schema owner (hrisctl): hris_app cannot write the
// platform table tenants. A taken slug returns ErrSlugTaken and changes
// nothing, also when two calls race for the same slug.
func Create(ctx context.Context, db platform.TxBeginner, keys *fieldcrypt.Keyring, p CreateParams, now time.Time) (Created, error) {
	p, err := normalize(p)
	if err != nil {
		return Created{}, err
	}
	token, tokenHash, err := newToken()
	if err != nil {
		return Created{}, err
	}

	var out Created
	err = platform.InTx(ctx, db, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := tenantdb.New(tx)
		row, err := q.CreateTenant(ctx, tenantdb.CreateTenantParams{Slug: p.Slug, Name: p.Name})
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %q", ErrSlugTaken, p.Slug)
		}
		if err != nil {
			return fmt.Errorf("insert tenant: %w", err)
		}
		t := Tenant(row)

		// From here on every write goes through RLS like the app's own.
		if err := platform.SetTenantSession(ctx, tx, t.Session(uuid.Nil)); err != nil {
			return err
		}
		if _, err := keys.CreateTenantKey(ctx, tx, t.ID); err != nil {
			return err
		}

		roleIDs := make(map[string]uuid.UUID, len(DefaultRoles))
		for _, r := range DefaultRoles {
			id, err := q.CreateRole(ctx, tenantdb.CreateRoleParams{TenantID: t.ID, Code: r.Code, Name: r.Name})
			if err != nil {
				return fmt.Errorf("insert role %s: %w", r.Code, err)
			}
			roleIDs[r.Code] = id
		}

		userID, err := q.CreateInvitedUser(ctx, tenantdb.CreateInvitedUserParams{TenantID: t.ID, Email: p.AdminEmail})
		if err != nil {
			return fmt.Errorf("insert admin user: %w", err)
		}
		if err := q.AddUserRole(ctx, tenantdb.AddUserRoleParams{
			TenantID: t.ID, UserID: userID, RoleID: roleIDs[RoleSuperAdmin],
		}); err != nil {
			return fmt.Errorf("assign super admin role: %w", err)
		}
		expiresAt := now.Add(InviteTTL)
		if err := q.CreateUserToken(ctx, tenantdb.CreateUserTokenParams{
			TenantID: t.ID, UserID: userID, Kind: tokenKindInvite, TokenHash: tokenHash, ExpiresAt: expiresAt,
		}); err != nil {
			return fmt.Errorf("insert invitation: %w", err)
		}

		if _, err := audit.Write(ctx, tx, t.Session(uuid.Nil), audit.Entry{
			Action: ActionTenantCreate, EntityType: "tenant", EntityID: t.ID,
			After: map[string]string{"slug": t.Slug, "name": t.Name},
		}); err != nil {
			return err
		}
		if _, err := audit.Write(ctx, tx, t.Session(uuid.Nil), audit.Entry{
			Action: ActionUserInvite, EntityType: "user", EntityID: userID,
			After: map[string]any{"roles": []string{RoleSuperAdmin}},
		}); err != nil {
			return err
		}

		out = Created{Tenant: t, AdminUserID: userID, AdminEmail: p.AdminEmail, InviteToken: token, InviteExpiresAt: expiresAt}
		return nil
	})
	if err != nil {
		return Created{}, err
	}
	return out, nil
}

// URL returns the address of the tenant with slug under base, the web app
// origin without a subdomain: base http://localhost:5173 and slug nusantara
// give http://nusantara.localhost:5173.
func URL(base *url.URL, slug string) *url.URL {
	return &url.URL{Scheme: base.Scheme, Host: slug + "." + base.Host}
}

// InviteURL returns the invitation link for token at the tenant's address.
func InviteURL(base *url.URL, slug, token string) string {
	u := URL(base, slug)
	u.Path = InvitePath
	u.Fragment = "token=" + token
	return u.String()
}

func normalize(p CreateParams) (CreateParams, error) {
	p.Slug = strings.TrimSpace(p.Slug)
	if err := ValidateSlug(p.Slug); err != nil {
		return p, err
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	email := strings.ToLower(strings.TrimSpace(p.AdminEmail))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		return p, fmt.Errorf("%w: admin email %q is not a plain email address", ErrInvalidInput, p.AdminEmail)
	}
	p.AdminEmail = email
	return p, nil
}

// newToken returns a random URL-safe token and its SHA-256.
func newToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("generate token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}
