package employee

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// revealSnapshot is what the audit log keeps of a reveal: the field, never
// the value.
type revealSnapshot struct {
	Field         string     `json:"field"`
	BankAccountID *uuid.UUID `json:"bank_account_id,omitempty"`
}

// Reveal returns the clear NIK, NPWP (of the tax profile in force) or bank
// account number for Super Admin and HR Admin, and audits it.
func (s *Service) Reveal(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeRevealRequest) (httpapi.EmployeeReveal, error) {
	out := httpapi.EmployeeReveal{Field: httpapi.EmployeeRevealField(in.Field)}
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeeIdentityReveal, id); err != nil {
			return err
		}
		snap := revealSnapshot{Field: string(in.Field)}
		switch in.Field {
		case httpapi.EmployeeRevealRequestFieldNik:
			e, err := t.q.GetEmployee(ctx, id)
			if err != nil {
				return fmt.Errorf("employee: get: %w", err)
			}
			v, err := t.cipher.OpenString(fieldNIK, e.Nik)
			if err != nil {
				return err
			}
			out.Value = &v
		case httpapi.EmployeeRevealRequestFieldNpwp:
			p, err := t.q.CurrentTaxProfile(ctx, employeedb.CurrentTaxProfileParams{EmployeeID: id, Today: t.today})
			if err != nil && !isNoRows(err) {
				return fmt.Errorf("employee: tax profile: %w", err)
			}
			if err == nil && p.Npwp != nil {
				v, err := t.cipher.OpenString(fieldNPWP, p.Npwp)
				if err != nil {
					return err
				}
				out.Value = &v
			}
		case httpapi.EmployeeRevealRequestFieldBankAccount:
			if in.BankAccountID == nil {
				return invalid(fieldError("bank_account_id", httpapi.FieldCodeRequired, "Pilih rekening yang ingin ditampilkan."))
			}
			a, err := t.q.GetBankAccount(ctx, employeedb.GetBankAccountParams{ID: *in.BankAccountID, EmployeeID: id})
			if isNoRows(err) {
				return errBankAccountNotFound
			}
			if err != nil {
				return fmt.Errorf("employee: bank account: %w", err)
			}
			v, err := t.cipher.OpenString(fieldAccountNumber, a.AccountNumber)
			if err != nil {
				return err
			}
			out.Value = &v
			snap.BankAccountID = in.BankAccountID
		default:
			return invalid(fieldError("field", httpapi.FieldCodeInvalid, "Field tidak dikenal."))
		}
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionReveal, EntityType: auditEntityEmployee, EntityID: id, After: snap,
		})
	})
	return out, err
}
