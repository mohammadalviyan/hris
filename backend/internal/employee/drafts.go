package employee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// K03 drafts (HRIS-011). The add/edit form holds NIK, NPWP, bank account
// numbers and, for Super Admin, the salary, so drafts live on the server:
// the whole form is one opaque JSON object sealed with fieldcrypt. A draft
// is private to its owner (queries filter owner_user_id = app_user_id());
// another user's draft is 404, Super Admin included. A draft expires 30
// days after its last save; expired drafts are never returned and are
// deleted lazily by List and Create.
const (
	ActionDraftCreate = "employee_draft.create"
	ActionDraftDelete = "employee_draft.delete"
	auditEntityDraft  = "employee_draft"

	// maxDraftPayload bounds the serialized payload.
	maxDraftPayload = 64 << 10
	// maxDrafts is the number of active drafts one user may hold.
	maxDrafts = 20
	// draftSalaryKey is the top-level payload key of the salary step, only
	// for holders of rbac.EmployeeSalaryManage.
	draftSalaryKey = "salary"
)

var errDraftNotFound = httpapi.NewNotFoundError("Draf tidak ditemukan.")

// draftField is the fieldcrypt field of a draft payload. The draft id is
// part of it, so a sealed payload copied to another draft (of another
// owner) fails to open.
func draftField(id uuid.UUID) string { return "employee_drafts.payload:" + id.String() }

// ListDrafts returns the caller's drafts that have not expired, newest
// update first, without payload. Edit drafts of employees the caller no
// longer reaches are left out.
func (s *Service) ListDrafts(ctx context.Context, c Caller, params httpapi.ListEmployeeDraftsParams) (httpapi.EmployeeDraftList, error) {
	out := httpapi.EmployeeDraftList{Items: []httpapi.EmployeeDraftSummary{}}
	err := s.inTx(ctx, c, func(t *txn) error {
		if err := t.q.DeleteExpiredDrafts(ctx); err != nil {
			return fmt.Errorf("employee: delete expired drafts: %w", err)
		}
		rows, err := t.q.ListDrafts(ctx, params.EmployeeID)
		if err != nil {
			return fmt.Errorf("employee: list drafts: %w", err)
		}
		for _, r := range rows {
			if ok, err := s.draftReach(ctx, t, c, r.EmployeeID); err != nil {
				return err
			} else if !ok {
				continue
			}
			out.Items = append(out.Items, draftSummary(r))
		}
		return nil
	})
	return out, err
}

// CreateDraft saves a new draft owned by the caller.
func (s *Service) CreateDraft(ctx context.Context, c Caller, in httpapi.EmployeeDraftCreate) (httpapi.EmployeeDraftSummary, error) {
	var out httpapi.EmployeeDraftSummary
	plain, err := draftPayload(c, in.Payload)
	if err != nil {
		return out, err
	}
	id := uuid.New()
	err = s.inTx(ctx, c, func(t *txn) error {
		if in.EmployeeID != nil {
			if ok, err := s.draftReach(ctx, t, c, in.EmployeeID); err != nil {
				return err
			} else if !ok {
				return invalid(fieldError("employee_id", httpapi.FieldCodeInvalid, "Karyawan tidak ditemukan."))
			}
		}
		if err := t.q.DeleteExpiredDrafts(ctx); err != nil {
			return fmt.Errorf("employee: delete expired drafts: %w", err)
		}
		if err := t.q.LockDraftOwner(ctx); err != nil {
			return fmt.Errorf("employee: lock drafts: %w", err)
		}
		n, err := t.q.CountDrafts(ctx)
		if err != nil {
			return fmt.Errorf("employee: count drafts: %w", err)
		}
		if n >= maxDrafts {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Anda sudah punya %d draf. Hapus draf yang tidak dipakai sebelum menyimpan draf baru.", maxDrafts))
		}
		sealed, err := t.cipher.Seal(draftField(id), plain)
		if err != nil {
			return fmt.Errorf("employee: seal draft: %w", err)
		}
		row, err := t.q.InsertDraft(ctx, employeedb.InsertDraftParams{
			ID: id, TenantID: c.Tenant.ID, EmployeeID: in.EmployeeID,
			Step: int16(in.Step), Title: in.Title, Payload: sealed, //nolint:gosec // G115: step is 1..4 (contract)
		})
		if uniqueViolation(err) == "employee_drafts_owner_employee_key" {
			return httpapi.NewConflictError("Anda sudah punya draf perubahan untuk karyawan ini. Buka draf itu untuk melanjutkan.")
		}
		if err != nil {
			return fmt.Errorf("employee: insert draft: %w", err)
		}
		out = draftSummary(employeedb.ListDraftsRow(row))
		return s.auditDraft(ctx, t, c, audit.Entry{
			Action: ActionDraftCreate, EntityType: auditEntityDraft, EntityID: id,
			After: draftSnapshot{EmployeeID: in.EmployeeID, Step: in.Step},
		})
	})
	return out, err
}

// GetDraft returns one of the caller's drafts with its payload. The salary
// step is dropped when the caller no longer holds the salary permission.
func (s *Service) GetDraft(ctx context.Context, c Caller, id uuid.UUID) (httpapi.EmployeeDraft, error) {
	var out httpapi.EmployeeDraft
	err := s.inTx(ctx, c, func(t *txn) error {
		row, err := t.q.GetDraft(ctx, id)
		if isNoRows(err) {
			return errDraftNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: get draft: %w", err)
		}
		if ok, err := s.draftReach(ctx, t, c, row.EmployeeID); err != nil {
			return err
		} else if !ok {
			return errDraftNotFound
		}
		plain, err := t.cipher.Open(draftField(id), row.Payload)
		if err != nil {
			return fmt.Errorf("employee: open draft: %w", err)
		}
		payload := httpapi.EmployeeDraftPayload{}
		dec := json.NewDecoder(bytes.NewReader(plain))
		dec.UseNumber() // keep numbers exactly as saved
		if err := dec.Decode(&payload); err != nil {
			return fmt.Errorf("employee: decode draft: %w", err)
		}
		if !c.Subject.Can(rbac.EmployeeSalaryManage) {
			delete(payload, draftSalaryKey)
		}
		out = httpapi.EmployeeDraft{
			ID: row.ID, EmployeeID: row.EmployeeID, Step: int32(row.Step), Title: row.Title,
			Payload: payload, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ExpiresAt: row.ExpiresAt,
		}
		return nil
	})
	return out, err
}

// UpdateDraft replaces step, title and payload of one of the caller's
// drafts and moves its expiry to 30 days from now. Not audited: saving a
// step changes no employee data.
func (s *Service) UpdateDraft(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeDraftUpdate) (httpapi.EmployeeDraftSummary, error) {
	var out httpapi.EmployeeDraftSummary
	plain, err := draftPayload(c, in.Payload)
	if err != nil {
		return out, err
	}
	err = s.inTx(ctx, c, func(t *txn) error {
		cur, err := t.q.GetDraft(ctx, id)
		if isNoRows(err) {
			return errDraftNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: get draft: %w", err)
		}
		if ok, err := s.draftReach(ctx, t, c, cur.EmployeeID); err != nil {
			return err
		} else if !ok {
			return errDraftNotFound
		}
		sealed, err := t.cipher.Seal(draftField(id), plain)
		if err != nil {
			return fmt.Errorf("employee: seal draft: %w", err)
		}
		row, err := t.q.UpdateDraft(ctx, employeedb.UpdateDraftParams{
			ID: id, Step: int16(in.Step), Title: in.Title, Payload: sealed, //nolint:gosec // G115: step is 1..4 (contract)
		})
		if isNoRows(err) {
			return errDraftNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: update draft: %w", err)
		}
		out = draftSummary(employeedb.ListDraftsRow(row))
		return nil
	})
	return out, err
}

// DeleteDraft deletes one of the caller's drafts, also an edit draft of an
// employee the caller no longer reaches.
func (s *Service) DeleteDraft(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.inTx(ctx, c, func(t *txn) error {
		row, err := t.q.DeleteDraft(ctx, id)
		if isNoRows(err) {
			return errDraftNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: delete draft: %w", err)
		}
		return s.auditDraft(ctx, t, c, audit.Entry{
			Action: ActionDraftDelete, EntityType: auditEntityDraft, EntityID: id,
			Before: draftSnapshot{EmployeeID: row.EmployeeID},
		})
	})
}

// draftSnapshot is the audit view of a draft: never the form contents.
type draftSnapshot struct {
	EmployeeID *uuid.UUID `json:"employee_id"`
	Step       int32      `json:"step,omitempty"`
}

// auditDraft writes a draft entry. It carries no employee_id, so it stays
// out of the employee's history tab (nothing about the employee changed).
func (s *Service) auditDraft(ctx context.Context, t *txn, c Caller, e audit.Entry) error {
	e.IP = c.IP
	_, err := audit.Write(ctx, t.tx, c.session(), e)
	return err
}

// draftReach reports whether the caller may still work on a draft for
// employeeID: always for an add draft (nil), else the employee must be in
// the caller's employees.manage reach.
func (s *Service) draftReach(ctx context.Context, t *txn, c Caller, employeeID *uuid.UUID) (bool, error) {
	if employeeID == nil {
		return true, nil
	}
	_, err := s.reach(ctx, t, c, rbac.EmployeesManage, *employeeID)
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	return err == nil, err
}

// draftPayload checks a payload and returns it serialized: at most 64 KiB,
// and the salary step only from holders of employees.salary.manage.
func draftPayload(c Caller, p httpapi.EmployeeDraftPayload) ([]byte, error) {
	if p == nil {
		p = httpapi.EmployeeDraftPayload{}
	}
	var errs []httpapi.FieldError
	if _, ok := p[draftSalaryKey]; ok && !c.Subject.Can(rbac.EmployeeSalaryManage) {
		errs = append(errs, fieldError("payload."+draftSalaryKey, httpapi.FieldCodeUnknownField,
			"Gaji hanya diisi oleh Super Admin atau Payroll Admin."))
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("employee: encode draft: %w", err)
	}
	if len(b) > maxDraftPayload {
		errs = append(errs, fieldError("payload", httpapi.FieldCodeTooLarge, "Isi draf terlalu besar (maksimal 64 KiB)."))
	}
	if len(errs) > 0 {
		return nil, invalid(errs...)
	}
	return b, nil
}

func draftSummary(r employeedb.ListDraftsRow) httpapi.EmployeeDraftSummary {
	return httpapi.EmployeeDraftSummary{
		ID: r.ID, EmployeeID: r.EmployeeID, Step: int32(r.Step), Title: r.Title,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ExpiresAt: r.ExpiresAt,
	}
}

func (h *Handler) ListEmployeeDrafts(ctx context.Context, req httpapi.ListEmployeeDraftsRequestObject) (httpapi.ListEmployeeDraftsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.ListDrafts(ctx, c, req.Params)
	if err != nil {
		return nil, err
	}
	return httpapi.ListEmployeeDrafts200JSONResponse(out), nil
}

func (h *Handler) CreateEmployeeDraft(ctx context.Context, req httpapi.CreateEmployeeDraftRequestObject) (httpapi.CreateEmployeeDraftResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateDraft(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeDraft201JSONResponse(out), nil
}

func (h *Handler) GetEmployeeDraft(ctx context.Context, req httpapi.GetEmployeeDraftRequestObject) (httpapi.GetEmployeeDraftResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetDraft(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployeeDraft200JSONResponse{
		Body: out, Headers: httpapi.GetEmployeeDraft200ResponseHeaders{CacheControl: noStore()},
	}, nil
}

func (h *Handler) UpdateEmployeeDraft(ctx context.Context, req httpapi.UpdateEmployeeDraftRequestObject) (httpapi.UpdateEmployeeDraftResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateDraft(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateEmployeeDraft200JSONResponse(out), nil
}

func (h *Handler) DeleteEmployeeDraft(ctx context.Context, req httpapi.DeleteEmployeeDraftRequestObject) (httpapi.DeleteEmployeeDraftResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteDraft(ctx, c, req.ID); err != nil {
		return nil, err
	}
	return httpapi.DeleteEmployeeDraft204Response{}, nil
}
