package org

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/oapi-codegen/nullable"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org/orgdb"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// entityRow is an entities row as the queries return it.
type entityRow = orgdb.ListEntitiesRow

const entityNotFound = "Entitas tidak ditemukan."

// ListEntities returns the entities in the caller's reach of
// organization.view: all for Super Admin, else the entity scope.
func (s *Service) ListEntities(ctx context.Context, c Caller) ([]httpapi.Entity, error) {
	f := c.Subject.Filter(rbac.OrganizationView)
	out := []httpapi.Entity{}
	if !f.All && len(f.EntityIDs) == 0 {
		return out, nil
	}
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		rows, err := q.ListEntities(ctx, orgdb.ListEntitiesParams{ScopeAll: f.All, ScopeEntityIds: nonNil(f.EntityIDs)})
		if err != nil {
			return fmt.Errorf("org: list entities: %w", err)
		}
		ciph, err := s.cipher(ctx, tx, c)
		if err != nil {
			return err
		}
		for _, r := range rows {
			e, err := entityOut(ciph, r)
			if err != nil {
				return err
			}
			out = append(out, e)
		}
		return nil
	})
	return out, err
}

// GetEntity returns one entity in the caller's reach; others are 404.
func (s *Service) GetEntity(ctx context.Context, c Caller, id uuid.UUID) (httpapi.Entity, error) {
	f := c.Subject.Filter(rbac.OrganizationView)
	if !f.CoversEntity(id) {
		return httpapi.Entity{}, httpapi.NewNotFoundError(entityNotFound)
	}
	var out httpapi.Entity
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		r, err := q.GetEntity(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(entityNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: get entity: %w", err)
		}
		ciph, err := s.cipher(ctx, tx, c)
		if err != nil {
			return err
		}
		out, err = entityOut(ciph, entityRow(r))
		return err
	})
	return out, err
}

// CreateEntity adds an entity. Only settings.company holders (Super Admin)
// reach it, by the operation rule, until the user decides whether a scoped
// HR Admin may (docs/08-open-questions.md).
func (s *Service) CreateEntity(ctx context.Context, c Caller, in httpapi.EntityCreate) (httpapi.Entity, error) {
	var errs []httpapi.FieldError
	name := strings.TrimSpace(in.LegalName)
	if name == "" {
		errs = append(errs, required("legal_name"))
	}
	rate, fe := parseJKK("jkk_risk_rate", in.JkkRiskRate)
	if fe != nil {
		errs = append(errs, *fe)
	}
	if len(errs) > 0 {
		return httpapi.Entity{}, invalid(errs...)
	}
	var out httpapi.Entity
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		ciph, err := s.cipher(ctx, tx, c)
		if err != nil {
			return err
		}
		npwp, bidx, err := sealNPWP(ciph, in.Npwp)
		if err != nil {
			return err
		}
		id, err := q.CreateEntity(ctx, orgdb.CreateEntityParams{
			TenantID: c.Tenant.ID, LegalName: name, Npwp: npwp, NpwpBidx: bidx,
			BpjsTkNumber: trimmedOrNil(in.BpjsTkNumber), BpjsKesNumber: trimmedOrNil(in.BpjsKesNumber),
			Address: trimmedOrNil(in.Address), JkkRiskRate: rate, CreatedBy: c.createdBy(),
		})
		if err != nil {
			return entityWriteError(err)
		}
		r, err := q.GetEntity(ctx, id)
		if err != nil {
			return fmt.Errorf("org: reload entity: %w", err)
		}
		if out, err = entityOut(ciph, entityRow(r)); err != nil {
			return err
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionEntityCreate, EntityType: "entity", EntityID: id, After: entitySnapshot(out),
		})
	})
	return out, err
}

// UpdateEntity changes an entity the caller's organization.manage reach
// covers (entity scope or Super Admin); others are 404.
func (s *Service) UpdateEntity(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EntityUpdate) (httpapi.Entity, error) {
	if !c.Subject.Filter(rbac.OrganizationManage).CoversEntity(id) {
		return httpapi.Entity{}, httpapi.NewNotFoundError(entityNotFound)
	}
	var errs []httpapi.FieldError
	var name string
	if in.LegalName != nil {
		if name = strings.TrimSpace(*in.LegalName); name == "" {
			errs = append(errs, required("legal_name"))
		}
	}
	var rate *string
	if in.JkkRiskRate != nil {
		r, fe := parseJKK("jkk_risk_rate", *in.JkkRiskRate)
		if fe != nil {
			errs = append(errs, *fe)
		}
		rate = &r
	}
	if len(errs) > 0 {
		return httpapi.Entity{}, invalid(errs...)
	}
	var out httpapi.Entity
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		cur, err := q.GetEntityForUpdate(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(entityNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock entity: %w", err)
		}
		ciph, err := s.cipher(ctx, tx, c)
		if err != nil {
			return err
		}
		before, err := entityOut(ciph, entityRow(cur))
		if err != nil {
			return err
		}
		p := orgdb.UpdateEntityParams{
			ID: id, LegalName: cur.LegalName,
			BpjsTkNumber: cur.BpjsTkNumber, BpjsKesNumber: cur.BpjsKesNumber, Address: cur.Address,
			JkkRiskRate: before.JkkRiskRate,
		}
		if in.LegalName != nil {
			p.LegalName = name
		}
		if in.Npwp.IsSpecified() {
			p.SetNpwp = true
			var v *string
			if !in.Npwp.IsNull() {
				n := in.Npwp.MustGet()
				v = &n
			}
			if p.Npwp, p.NpwpBidx, err = sealNPWP(ciph, v); err != nil {
				return err
			}
		}
		p.BpjsTkNumber = patchString(in.BpjsTkNumber, p.BpjsTkNumber)
		p.BpjsKesNumber = patchString(in.BpjsKesNumber, p.BpjsKesNumber)
		p.Address = patchString(in.Address, p.Address)
		if rate != nil {
			p.JkkRiskRate = rate
		}
		if err := q.UpdateEntity(ctx, p); err != nil {
			return entityWriteError(err)
		}
		r, err := q.GetEntity(ctx, id)
		if err != nil {
			return fmt.Errorf("org: reload entity: %w", err)
		}
		if out, err = entityOut(ciph, entityRow(r)); err != nil {
			return err
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionEntityUpdate, EntityType: "entity", EntityID: id,
			Before: entitySnapshot(before), After: entitySnapshot(out),
		})
	})
	return out, err
}

// RevealEntity returns the plaintext NPWP of an entity the caller's
// organization.manage reach covers, and records the reveal.
func (s *Service) RevealEntity(ctx context.Context, c Caller, id uuid.UUID) (*string, error) {
	if !c.Subject.Filter(rbac.OrganizationManage).CoversEntity(id) {
		return nil, httpapi.NewNotFoundError(entityNotFound)
	}
	var npwp *string
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		r, err := q.GetEntity(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(entityNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: get entity: %w", err)
		}
		if r.Npwp != nil {
			ciph, err := s.cipher(ctx, tx, c)
			if err != nil {
				return err
			}
			v, err := ciph.OpenString(fieldEntityNPWP, r.Npwp)
			if err != nil {
				return fmt.Errorf("org: open npwp: %w", err)
			}
			npwp = &v
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionEntityReveal, EntityType: "entity", EntityID: id,
			After: map[string]any{"fields": []string{"npwp"}},
		})
	})
	return npwp, err
}

func entityWriteError(err error) error {
	if code, constraint := pgError(err); code == sqlStateUniqueViolation && constraint == "entities_tenant_npwp_bidx_key" {
		return invalid(fieldError("npwp", httpapi.FieldCodeDuplicate, "NPWP ini sudah dipakai entitas lain."))
	}
	return fmt.Errorf("org: write entity: %w", err)
}

func entityOut(ciph *fieldcrypt.TenantCipher, r entityRow) (httpapi.Entity, error) {
	e := httpapi.Entity{
		ID: r.ID, LegalName: r.LegalName, BpjsTkNumber: r.BpjsTkNumber, BpjsKesNumber: r.BpjsKesNumber,
		Address: r.Address, JkkRiskRate: formatRate(r.JkkRiskRate),
	}
	if r.Npwp != nil {
		v, err := ciph.OpenString(fieldEntityNPWP, r.Npwp)
		if err != nil {
			return e, fmt.Errorf("org: open npwp: %w", err)
		}
		m := MaskID(v)
		e.NpwpMasked = &m
	}
	return e, nil
}

// entitySnapshot is the audit view of an entity: NPWP masked.
func entitySnapshot(e httpapi.Entity) map[string]any {
	return map[string]any{
		"legal_name": e.LegalName, "npwp_masked": e.NpwpMasked,
		"bpjs_tk_number": e.BpjsTkNumber, "bpjs_kes_number": e.BpjsKesNumber,
		"address": e.Address, "jkk_risk_rate": e.JkkRiskRate,
	}
}

// sealNPWP encrypts an NPWP and computes its blind index; nil stays nil.
func sealNPWP(ciph *fieldcrypt.TenantCipher, npwp *string) (sealed, bidx []byte, err error) {
	if npwp == nil {
		return nil, nil, nil
	}
	if sealed, err = ciph.SealString(fieldEntityNPWP, *npwp); err != nil {
		return nil, nil, fmt.Errorf("org: seal npwp: %w", err)
	}
	return sealed, ciph.BlindIndex(fieldEntityNPWP, []byte(*npwp)), nil
}

// MaskID masks an identifier for display: the first and last four
// characters stay, the rest become '*' ("0012********1000").
func MaskID(v string) string {
	if len(v) <= 8 {
		return strings.Repeat("*", len(v))
	}
	return v[:4] + strings.Repeat("*", len(v)-8) + v[len(v)-4:]
}

// parseJKK checks a JKK rate: a decimal fraction above 0 and below 0.1
// (the contract pattern already allows only "0." and up to 5 digits).
func parseJKK(field, v string) (string, *httpapi.FieldError) {
	digits, ok := strings.CutPrefix(v, "0.")
	if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" || len(digits) > 5 {
		fe := fieldError(field, httpapi.FieldCodeInvalidFormat, "Tulis tarif sebagai pecahan desimal, mis. 0.0024 untuk 0,24%.")
		return "", &fe
	}
	if strings.Trim(digits, "0") == "" {
		fe := fieldError(field, httpapi.FieldCodeTooSmall, "Tarif JKK harus lebih dari 0.")
		return "", &fe
	}
	if digits[0] != '0' {
		fe := fieldError(field, httpapi.FieldCodeTooLarge, "Tarif JKK harus kurang dari 0,1 (10%).")
		return "", &fe
	}
	return "0." + strings.TrimRight(digits, "0"), nil
}

// formatRate writes a numeric fraction without trailing zeros ("0.0024");
// NULL gives nil.
func formatRate(n pgtype.Numeric) *string {
	if !n.Valid || n.Int == nil || n.NaN {
		return nil
	}
	neg := n.Int.Sign() < 0
	digits := new(big.Int).Abs(n.Int).String()
	exp := int(n.Exp)
	var s string
	switch {
	case exp >= 0:
		s = digits + strings.Repeat("0", exp)
	default:
		frac := -exp
		if len(digits) <= frac {
			digits = strings.Repeat("0", frac-len(digits)+1) + digits
		}
		whole, dec := digits[:len(digits)-frac], strings.TrimRight(digits[len(digits)-frac:], "0")
		s = whole
		if dec != "" {
			s += "." + dec
		}
	}
	if neg {
		s = "-" + s
	}
	return &s
}

// trimmedOrNil trims an optional text; empty becomes nil.
func trimmedOrNil(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

// patchString applies a PATCH field to cur: unspecified keeps cur, null
// clears it, a value replaces it (trimmed; blank clears).
func patchString(v nullable.Nullable[string], cur *string) *string {
	if !v.IsSpecified() {
		return cur
	}
	if v.IsNull() {
		return nil
	}
	s := v.MustGet()
	return trimmedOrNil(&s)
}

// nullablePtr turns a specified PATCH value into a pointer (nil for null).
func nullablePtr[T any](v nullable.Nullable[T]) *T {
	if v.IsNull() || !v.IsSpecified() {
		return nil
	}
	x := v.MustGet()
	return &x
}

func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
