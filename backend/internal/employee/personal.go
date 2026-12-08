package employee

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Family, tax profile, BPJS and bank accounts (K02 tabs).

func familyOut(rows []employeedb.EmployeeFamily) []httpapi.EmployeeFamilyMember {
	out := make([]httpapi.EmployeeFamilyMember, 0, len(rows))
	for _, f := range rows {
		out = append(out, httpapi.EmployeeFamilyMember{
			ID: f.ID, Name: f.Name, Relation: httpapi.FamilyRelation(f.Relation), BirthDate: apiDatePtr(f.BirthDate),
			IsTaxDependent: f.IsTaxDependent, IsBpjsDependent: f.IsBpjsDependent,
		})
	}
	return out
}

// GetFamily returns the family members.
func (s *Service) GetFamily(ctx context.Context, c Caller, id uuid.UUID) ([]httpapi.EmployeeFamilyMember, error) {
	var out []httpapi.EmployeeFamilyMember
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesView, id); err != nil {
			return err
		}
		rows, err := t.q.ListFamily(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: family: %w", err)
		}
		out = familyOut(rows)
		return nil
	})
	return out, err
}

type familySnapshot struct {
	Name     string `json:"name"`
	Relation string `json:"relation"`
}

// ReplaceFamily replaces the whole family list.
func (s *Service) ReplaceFamily(ctx context.Context, c Caller, id uuid.UUID, items []httpapi.EmployeeFamilyMemberInput) ([]httpapi.EmployeeFamilyMember, error) {
	var out []httpapi.EmployeeFamilyMember
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesManage, id); err != nil {
			return err
		}
		var errs []httpapi.FieldError
		spouses := 0
		for i, m := range items {
			prefix := fmt.Sprintf("items[%d].", i)
			if strings.TrimSpace(m.Name) == "" {
				errs = append(errs, required(prefix+"name"))
			}
			if m.BirthDate != nil && day(*m.BirthDate).After(t.today) {
				errs = append(errs, fieldError(prefix+"birth_date", httpapi.FieldCodeInvalid, "Tanggal lahir tidak boleh di masa depan."))
			}
			if m.Relation == httpapi.FamilyRelationSpouse {
				spouses++
				if spouses > 1 {
					errs = append(errs, fieldError(prefix+"relation", httpapi.FieldCodeInvalid, "Hanya satu suami/istri yang dicatat."))
				}
			}
		}
		if len(errs) > 0 {
			return invalid(errs...)
		}
		before, err := t.q.ListFamily(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: family: %w", err)
		}
		if err := t.q.DeleteFamily(ctx, id); err != nil {
			return fmt.Errorf("employee: delete family: %w", err)
		}
		for _, m := range items {
			if err := t.q.InsertFamilyMember(ctx, employeedb.InsertFamilyMemberParams{
				TenantID: c.Tenant.ID, EmployeeID: id, Name: strings.TrimSpace(m.Name), Relation: string(m.Relation),
				BirthDate: dayPtr(m.BirthDate), IsTaxDependent: m.IsTaxDependent, IsBpjsDependent: m.IsBpjsDependent,
				CreatedBy: c.createdBy(),
			}); err != nil {
				return fmt.Errorf("employee: insert family: %w", err)
			}
		}
		rows, err := t.q.ListFamily(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: family: %w", err)
		}
		snap := func(rows []employeedb.EmployeeFamily) []familySnapshot {
			out := make([]familySnapshot, 0, len(rows))
			for _, r := range rows {
				out = append(out, familySnapshot{Name: r.Name, Relation: r.Relation})
			}
			return out
		}
		if err := writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionFamilyReplace, EntityType: auditEntityEmployee, EntityID: id,
			Before: snap(before), After: snap(rows),
		}); err != nil {
			return err
		}
		out = familyOut(rows)
		return nil
	})
	return out, err
}

func (s *Service) taxState(ctx context.Context, t *txn, id uuid.UUID) (httpapi.EmployeeTaxProfileState, error) {
	out := httpapi.EmployeeTaxProfileState{History: []httpapi.EmployeeTaxProfile{}}
	rows, err := t.q.ListTaxProfiles(ctx, employeedb.ListTaxProfilesParams{Today: t.today, EmployeeID: id})
	if err != nil {
		return out, fmt.Errorf("employee: tax profiles: %w", err)
	}
	for _, r := range rows {
		npwp, err := t.cipher.OpenString(fieldNPWP, r.Npwp)
		if err != nil {
			return out, err
		}
		p := httpapi.EmployeeTaxProfile{
			EffectiveFrom: apiDate(r.EffectiveFrom), IsCurrent: r.IsCurrent,
			PtkpStatus: httpapi.PtkpStatus(r.PtkpStatus), TerCategory: httpapi.TerCategory(r.TerCategory),
		}
		if r.Npwp != nil {
			p.NpwpMasked = strPtr(maskID(npwp))
		}
		out.History = append(out.History, p)
		if r.IsCurrent {
			cur := p
			out.Current = &cur
		}
	}
	return out, nil
}

// GetTaxProfile returns the tax profile in force and its history.
func (s *Service) GetTaxProfile(ctx context.Context, c Caller, id uuid.UUID) (httpapi.EmployeeTaxProfileState, error) {
	var out httpapi.EmployeeTaxProfileState
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesView, id); err != nil {
			return err
		}
		var err error
		out, err = s.taxState(ctx, t, id)
		return err
	})
	return out, err
}

type taxSnapshot struct {
	EffectiveFrom string  `json:"effective_from"`
	NpwpMasked    *string `json:"npwp_masked,omitempty"`
	PtkpStatus    string  `json:"ptkp_status"`
}

// SetTaxProfile adds the tax profile row of effective_from, or replaces the
// row of the same date.
func (s *Service) SetTaxProfile(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeTaxProfileSet) (httpapi.EmployeeTaxProfileState, error) {
	var out httpapi.EmployeeTaxProfileState
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesManage, id)
		if err != nil {
			return err
		}
		if err := s.setTaxProfileIn(ctx, t, c, id, pl.JoinDate, in); err != nil {
			return err
		}
		out, err = s.taxState(ctx, t, id)
		return err
	})
	return out, err
}

// setTaxProfileIn writes the tax profile row of in.EffectiveFrom inside t
// for an employee who joined on joinDate, with its audit entry.
func (s *Service) setTaxProfileIn(ctx context.Context, t *txn, c Caller, id uuid.UUID, joinDate time.Time, in httpapi.EmployeeTaxProfileSet) error {
	from := day(in.EffectiveFrom)
	var errs []httpapi.FieldError
	if from.Before(joinDate) {
		errs = append(errs, fieldError("effective_from", httpapi.FieldCodeInvalid,
			"Tanggal berlaku tidak boleh sebelum tanggal masuk ("+formatDate(joinDate)+")."))
	}
	var sealed, bidx []byte
	snap := taxSnapshot{EffectiveFrom: from.Format(time.DateOnly), PtkpStatus: string(in.PtkpStatus)}
	if in.Npwp != nil {
		bidx = t.cipher.BlindIndex(fieldNPWP, []byte(*in.Npwp))
		used, err := t.q.NpwpUsedByOther(ctx, employeedb.NpwpUsedByOtherParams{NpwpBidx: bidx, EmployeeID: id})
		if err != nil {
			return fmt.Errorf("employee: npwp used: %w", err)
		}
		if used {
			errs = append(errs, duplicate("npwp", "NPWP sudah dipakai karyawan lain."))
		}
		if sealed, err = t.cipher.SealString(fieldNPWP, *in.Npwp); err != nil {
			return err
		}
		snap.NpwpMasked = strPtr(maskID(*in.Npwp))
	}
	if len(errs) > 0 {
		return invalid(errs...)
	}
	// The profile in force on from before this change (the row being
	// replaced, or the previous one), for the history diff.
	var before any // untyped nil is stored as NULL
	prev, err := t.q.CurrentTaxProfile(ctx, employeedb.CurrentTaxProfileParams{EmployeeID: id, Today: from})
	switch {
	case err == nil:
		b := taxSnapshot{EffectiveFrom: prev.EffectiveFrom.Format(time.DateOnly), PtkpStatus: prev.PtkpStatus}
		if prev.Npwp != nil {
			v, err := t.cipher.OpenString(fieldNPWP, prev.Npwp)
			if err != nil {
				return err
			}
			b.NpwpMasked = strPtr(maskID(v))
		}
		before = b
	case !isNoRows(err):
		return fmt.Errorf("employee: tax profile: %w", err)
	}
	if err := t.q.UpsertTaxProfile(ctx, employeedb.UpsertTaxProfileParams{
		TenantID: c.Tenant.ID, EmployeeID: id, EffectiveFrom: from, Npwp: sealed, NpwpBidx: bidx,
		PtkpStatus: string(in.PtkpStatus), CreatedBy: c.createdBy(),
	}); err != nil {
		return fmt.Errorf("employee: upsert tax profile: %w", err)
	}
	return writeAudit(ctx, t, c, id, audit.Entry{
		Action: ActionTaxProfileSet, EntityType: auditEntityTaxProfile, EntityID: id, Before: before, After: snap,
	})
}

func bpjsOut(b employeedb.EmployeeBpj) httpapi.EmployeeBpjs {
	updated := b.UpdatedAt
	return httpapi.EmployeeBpjs{
		BpjsTkNumber: b.BpjsTkNumber, BpjsKesNumber: b.BpjsKesNumber, JpEnrolled: b.JpEnrolled,
		ExtraFamilyCount: b.ExtraFamilyCount, UpdatedAt: &updated,
	}
}

// GetBpjs returns the BPJS membership; empty when not set yet.
func (s *Service) GetBpjs(ctx context.Context, c Caller, id uuid.UUID) (httpapi.EmployeeBpjs, error) {
	var out httpapi.EmployeeBpjs
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesView, id); err != nil {
			return err
		}
		b, err := t.q.GetBpjs(ctx, id)
		if isNoRows(err) {
			// The column default: enrolled in JP until set.
			out = httpapi.EmployeeBpjs{JpEnrolled: true}
			return nil
		}
		if err != nil {
			return fmt.Errorf("employee: bpjs: %w", err)
		}
		out = bpjsOut(b)
		return nil
	})
	return out, err
}

// SetBpjs replaces the BPJS membership.
func (s *Service) SetBpjs(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeBpjsSet) (httpapi.EmployeeBpjs, error) {
	var out httpapi.EmployeeBpjs
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesManage, id); err != nil {
			return err
		}
		var before any
		if b, err := t.q.GetBpjs(ctx, id); err == nil {
			before = bpjsOut(b)
		} else if !isNoRows(err) {
			return fmt.Errorf("employee: bpjs: %w", err)
		}
		if err := t.q.UpsertBpjs(ctx, employeedb.UpsertBpjsParams{
			TenantID: c.Tenant.ID, EmployeeID: id, BpjsTkNumber: in.BpjsTkNumber,
			BpjsKesNumber: in.BpjsKesNumber, JpEnrolled: in.JpEnrolled,
			ExtraFamilyCount: in.ExtraFamilyCount, CreatedBy: c.createdBy(),
		}); err != nil {
			return fmt.Errorf("employee: upsert bpjs: %w", err)
		}
		b, err := t.q.GetBpjs(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: bpjs: %w", err)
		}
		out = bpjsOut(b)
		after := out
		after.UpdatedAt = nil
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionBpjsSet, EntityType: auditEntityBpjs, EntityID: id, Before: before, After: after,
		})
	})
	return out, err
}

func (s *Service) bankOut(t *txn, a employeedb.EmployeeBankAccount) (httpapi.EmployeeBankAccount, error) {
	number, err := t.cipher.OpenString(fieldAccountNumber, a.AccountNumber)
	if err != nil {
		return httpapi.EmployeeBankAccount{}, err
	}
	return httpapi.EmployeeBankAccount{
		ID: a.ID, BankCode: a.BankCode, AccountName: a.AccountName, AccountNumberMasked: maskTail(number),
		IsPrimary: a.IsPrimary, CreatedAt: a.CreatedAt,
	}, nil
}

type bankSnapshot struct {
	BankCode            string `json:"bank_code"`
	AccountName         string `json:"account_name"`
	AccountNumberMasked string `json:"account_number_masked"`
	IsPrimary           bool   `json:"is_primary"`
}

func bankSnap(a httpapi.EmployeeBankAccount) bankSnapshot {
	return bankSnapshot{BankCode: a.BankCode, AccountName: a.AccountName, AccountNumberMasked: a.AccountNumberMasked, IsPrimary: a.IsPrimary}
}

// ListBankAccounts returns the bank accounts, primary first, numbers
// masked.
func (s *Service) ListBankAccounts(ctx context.Context, c Caller, id uuid.UUID) ([]httpapi.EmployeeBankAccount, error) {
	out := []httpapi.EmployeeBankAccount{}
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesView, id); err != nil {
			return err
		}
		rows, err := t.q.ListBankAccounts(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: bank accounts: %w", err)
		}
		for _, r := range rows {
			a, err := s.bankOut(t, r)
			if err != nil {
				return err
			}
			out = append(out, a)
		}
		return nil
	})
	return out, err
}

// CreateBankAccount adds an account. The first account becomes primary;
// is_primary moves the primary mark to the new one.
func (s *Service) CreateBankAccount(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeBankAccountCreate) (httpapi.EmployeeBankAccount, error) {
	var out httpapi.EmployeeBankAccount
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesManage, id); err != nil {
			return err
		}
		var err error
		out, err = s.createBankAccountIn(ctx, t, c, id, in)
		return err
	})
	return out, err
}

// createBankAccountIn adds a bank account inside t, with its audit entry.
func (s *Service) createBankAccountIn(ctx context.Context, t *txn, c Caller, id uuid.UUID, in httpapi.EmployeeBankAccountCreate) (httpapi.EmployeeBankAccount, error) {
	var out httpapi.EmployeeBankAccount
	var errs []httpapi.FieldError
	name, code := strings.TrimSpace(in.AccountName), strings.TrimSpace(in.BankCode)
	if name == "" {
		errs = append(errs, required("account_name"))
	}
	if code == "" {
		errs = append(errs, required("bank_code"))
	}
	if len(errs) > 0 {
		return out, invalid(errs...)
	}
	n, err := t.q.CountBankAccounts(ctx, id)
	if err != nil {
		return out, fmt.Errorf("employee: count bank accounts: %w", err)
	}
	primary := n == 0 || (in.IsPrimary != nil && *in.IsPrimary)
	if primary && n > 0 {
		if err := t.q.ClearPrimaryBankAccount(ctx, id); err != nil {
			return out, fmt.Errorf("employee: clear primary: %w", err)
		}
	}
	sealed, err := t.cipher.SealString(fieldAccountNumber, in.AccountNumber)
	if err != nil {
		return out, err
	}
	row, err := t.q.InsertBankAccount(ctx, employeedb.InsertBankAccountParams{
		TenantID: c.Tenant.ID, EmployeeID: id, BankCode: code, AccountNumber: sealed,
		AccountName: name, IsPrimary: primary, CreatedBy: c.createdBy(),
	})
	if err != nil {
		return out, fmt.Errorf("employee: insert bank account: %w", err)
	}
	if out, err = s.bankOut(t, row); err != nil {
		return out, err
	}
	return out, writeAudit(ctx, t, c, id, audit.Entry{
		Action: ActionBankAccountCreate, EntityType: auditEntityBankAccount, EntityID: row.ID, After: bankSnap(out),
	})
}

var errBankAccountNotFound = httpapi.NewNotFoundError("Rekening tidak ditemukan.")

// UpdateBankAccount renames the holder or makes the account primary.
func (s *Service) UpdateBankAccount(ctx context.Context, c Caller, id, accountID uuid.UUID, in httpapi.EmployeeBankAccountUpdate) (httpapi.EmployeeBankAccount, error) {
	var out httpapi.EmployeeBankAccount
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesManage, id); err != nil {
			return err
		}
		row, err := t.q.GetBankAccount(ctx, employeedb.GetBankAccountParams{ID: accountID, EmployeeID: id})
		if isNoRows(err) {
			return errBankAccountNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: bank account: %w", err)
		}
		before, err := s.bankOut(t, row)
		if err != nil {
			return err
		}
		name, primary := row.AccountName, row.IsPrimary
		if in.AccountName != nil {
			name = strings.TrimSpace(*in.AccountName)
			if name == "" {
				return invalid(required("account_name"))
			}
		}
		if in.IsPrimary != nil && !row.IsPrimary {
			if err := t.q.ClearPrimaryBankAccount(ctx, id); err != nil {
				return fmt.Errorf("employee: clear primary: %w", err)
			}
			primary = true
		}
		row, err = t.q.UpdateBankAccount(ctx, employeedb.UpdateBankAccountParams{AccountName: name, IsPrimary: primary, ID: accountID})
		if err != nil {
			return fmt.Errorf("employee: update bank account: %w", err)
		}
		if out, err = s.bankOut(t, row); err != nil {
			return err
		}
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionBankAccountUpdate, EntityType: auditEntityBankAccount, EntityID: accountID,
			Before: bankSnap(before), After: bankSnap(out),
		})
	})
	return out, err
}

// DeleteBankAccount removes an account. The primary account goes only when
// it is the last one.
func (s *Service) DeleteBankAccount(ctx context.Context, c Caller, id, accountID uuid.UUID) error {
	return s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesManage, id); err != nil {
			return err
		}
		row, err := t.q.GetBankAccount(ctx, employeedb.GetBankAccountParams{ID: accountID, EmployeeID: id})
		if isNoRows(err) {
			return errBankAccountNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: bank account: %w", err)
		}
		if row.IsPrimary {
			n, err := t.q.CountBankAccounts(ctx, id)
			if err != nil {
				return fmt.Errorf("employee: count bank accounts: %w", err)
			}
			if n > 1 {
				return httpapi.NewConflictError("Rekening utama tidak bisa dihapus selama masih ada rekening lain. Jadikan rekening lain sebagai rekening utama dulu.")
			}
		}
		before, err := s.bankOut(t, row)
		if err != nil {
			return err
		}
		if err := t.q.DeleteBankAccount(ctx, accountID); err != nil {
			return fmt.Errorf("employee: delete bank account: %w", err)
		}
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionBankAccountDelete, EntityType: auditEntityBankAccount, EntityID: accountID, Before: bankSnap(before),
		})
	})
}
