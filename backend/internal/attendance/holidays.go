package attendance

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/attendance/attendancedb"
	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Years a holiday may fall in (the contract's year parameter and the
// CHECK on holidays and company_holidays).
const (
	MinHolidayYear = 2000
	MaxHolidayYear = 2100
)

const (
	companyHolidayNotFound = "Libur perusahaan tidak ditemukan."
	maxCompanyHolidayName  = 120
)

// visibility is whose company holidays a caller sees: those for every
// entity plus those of the entities in scope (entity scope, the entities
// of the branch scope) and of the employee's current job.
type visibility struct {
	all       bool
	entityIDs []uuid.UUID
	branchIDs []uuid.UUID
	own       *uuid.UUID
}

// calendarVisibility is the reach of GET /holidays: the user's work scope
// (Super Admin all) plus the entity of their own current job. It holds for
// every signed-in user, not through a permission.
func calendarVisibility(s rbac.Subject) visibility {
	return visibility{all: s.Scope.All, entityIDs: s.Scope.EntityIDs, branchIDs: s.Scope.BranchIDs, own: s.EmployeeID}
}

// settingsVisibility is the reach of the company holiday settings: the
// scope of settings.attendance_leave.
func settingsVisibility(f rbac.Filter) visibility {
	return visibility{all: f.All, entityIDs: f.EntityIDs, branchIDs: f.BranchIDs}
}

func yearRange(year int32) (from, to time.Time) {
	return time.Date(int(year), time.January, 1, 0, 0, 0, 0, time.UTC),
		time.Date(int(year), time.December, 31, 0, 0, 0, 0, time.UTC)
}

func (v visibility) list(ctx context.Context, q *attendancedb.Queries, year int32, only *uuid.UUID) ([]attendancedb.ListVisibleCompanyHolidaysRow, error) {
	from, to := yearRange(year)
	return q.ListVisibleCompanyHolidays(ctx, attendancedb.ListVisibleCompanyHolidaysParams{
		FromDate: from, ToDate: to, ScopeAll: v.all, ScopeEntityIds: nonNil(v.entityIDs),
		ScopeBranchIds: nonNil(v.branchIDs), OwnEmployeeID: v.own, OnlyEntityID: only,
	})
}

func (v visibility) sees(ctx context.Context, q *attendancedb.Queries, entityID uuid.UUID) (bool, error) {
	return q.EntityVisible(ctx, attendancedb.EntityVisibleParams{
		EntityID: entityID, ScopeAll: v.all, ScopeEntityIds: nonNil(v.entityIDs),
		ScopeBranchIds: nonNil(v.branchIDs), OwnEmployeeID: v.own,
	})
}

// ListHolidays returns the holiday calendar of a year: platform national
// holidays and cuti bersama merged with the company holidays the caller
// sees, sorted by date, kind (national, collective_leave, company) and
// name.
func (s *Service) ListHolidays(ctx context.Context, c Caller, year int32, entityID *uuid.UUID) (httpapi.HolidayList, error) {
	out := httpapi.HolidayList{Year: year, Items: []httpapi.Holiday{}}
	if year < MinHolidayYear || year > MaxHolidayYear {
		return out, invalid(fieldError("year", httpapi.FieldCodeInvalid, "Tahun harus antara 2000 dan 2100."))
	}
	v := calendarVisibility(c.Subject)
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *attendancedb.Queries) error {
		if entityID != nil {
			ok, err := v.sees(ctx, q, *entityID)
			if err != nil {
				return wrap("check entity", err)
			}
			if !ok {
				return invalid(fieldError("entity_id", httpapi.FieldCodeInvalid, "Entitas tidak ditemukan atau di luar lingkup data Anda."))
			}
		}
		from, to := yearRange(year)
		platform, err := q.ListPlatformHolidays(ctx, attendancedb.ListPlatformHolidaysParams{FromDate: from, ToDate: to})
		if err != nil {
			return wrap("list platform holidays", err)
		}
		company, err := v.list(ctx, q, year, entityID)
		if err != nil {
			return wrap("list company holidays", err)
		}
		out.Items = mergeHolidays(platform, company)
		return nil
	})
	return out, err
}

// mergeHolidays merges two lists already sorted by date: on the same date
// platform holidays (national before collective_leave) come before
// company holidays.
func mergeHolidays(platform []attendancedb.ListPlatformHolidaysRow, company []attendancedb.ListVisibleCompanyHolidaysRow) []httpapi.Holiday {
	out := make([]httpapi.Holiday, 0, len(platform)+len(company))
	i, j := 0, 0
	for i < len(platform) || j < len(company) {
		if j == len(company) || (i < len(platform) && !platform[i].Date.After(company[j].Date)) {
			p := platform[i]
			src := p.Source
			out = append(out, httpapi.Holiday{
				Date: openapi_types.Date{Time: p.Date}, Name: p.Name, Kind: httpapi.HolidayKind(p.Type), Source: &src,
			})
			i++
			continue
		}
		ch := company[j]
		id := ch.ID
		out = append(out, httpapi.Holiday{
			Date: openapi_types.Date{Time: ch.Date}, Name: ch.Name, Kind: httpapi.HolidayKindCompany,
			ID: &id, EntityID: ch.EntityID, EntityName: ch.EntityName,
		})
		j++
	}
	return out
}

// ListCompanyHolidays returns the company holidays of a year in the
// caller's settings.attendance_leave reach.
func (s *Service) ListCompanyHolidays(ctx context.Context, c Caller, year int32) ([]httpapi.CompanyHoliday, error) {
	out := []httpapi.CompanyHoliday{}
	if year < MinHolidayYear || year > MaxHolidayYear {
		return out, invalid(fieldError("year", httpapi.FieldCodeInvalid, "Tahun harus antara 2000 dan 2100."))
	}
	v := settingsVisibility(c.Subject.Filter(rbac.SettingsAttendanceLeave))
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *attendancedb.Queries) error {
		rows, err := v.list(ctx, q, year, nil)
		if err != nil {
			return wrap("list company holidays", err)
		}
		for _, r := range rows {
			out = append(out, companyHolidayOut(attendancedb.GetCompanyHolidayRow(r)))
		}
		return nil
	})
	return out, err
}

// CreateCompanyHoliday adds a company holiday for one entity the caller's
// entity scope covers, or for every entity (Super Admin only).
func (s *Service) CreateCompanyHoliday(ctx context.Context, c Caller, in httpapi.CompanyHolidayCreate) (httpapi.CompanyHoliday, error) {
	var errs []httpapi.FieldError
	name := strings.TrimSpace(in.Name)
	switch {
	case name == "":
		errs = append(errs, required("name"))
	case len([]rune(name)) > maxCompanyHolidayName:
		errs = append(errs, fieldError("name", httpapi.FieldCodeTooLong, "Paling banyak 120 karakter."))
	}
	if y := in.Date.Year(); y < MinHolidayYear || y > MaxHolidayYear {
		errs = append(errs, fieldError("date", httpapi.FieldCodeInvalid, "Tanggal harus antara tahun 2000 dan 2100."))
	}
	f := c.Subject.Filter(rbac.SettingsAttendanceLeave)
	if in.EntityID == nil && !f.All {
		errs = append(errs, fieldError("entity_id", httpapi.FieldCodeInvalid,
			"Pilih entitas. Libur untuk semua entitas hanya bisa dibuat Super Admin."))
	}
	var out httpapi.CompanyHoliday
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		if in.EntityID != nil {
			ok, err := q.EntityExists(ctx, *in.EntityID)
			if err != nil {
				return wrap("check entity", err)
			}
			if !ok || !f.CoversEntity(*in.EntityID) {
				errs = append(errs, fieldError("entity_id", httpapi.FieldCodeInvalid, "Entitas tidak ditemukan atau di luar lingkup data Anda."))
			}
		}
		if len(errs) > 0 {
			return invalid(errs...)
		}
		date := time.Date(in.Date.Year(), in.Date.Month(), in.Date.Day(), 0, 0, 0, 0, time.UTC)
		id, err := q.CreateCompanyHoliday(ctx, attendancedb.CreateCompanyHolidayParams{
			TenantID: c.Tenant.ID, Date: date, Name: name, EntityID: in.EntityID, CreatedBy: c.createdBy(),
		})
		if err != nil {
			if code, constraint := pgError(err); code == sqlStateUniqueViolation && constraint == "company_holidays_date_entity_key" {
				return invalid(fieldError("date", httpapi.FieldCodeDuplicate, "Sudah ada libur perusahaan di tanggal ini untuk entitas yang sama."))
			}
			return wrap("create company holiday", err)
		}
		r, err := q.GetCompanyHoliday(ctx, id)
		if err != nil {
			return wrap("reload company holiday", err)
		}
		out = companyHolidayOut(r)
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionCompanyHolidayCreate, EntityType: "company_holiday", EntityID: id, After: companyHolidaySnapshot(out),
		})
	})
	return out, err
}

// DeleteCompanyHoliday removes a company holiday. Holidays the caller does
// not see are 404; an all-entity holiday needs Super Admin and an entity
// holiday the entity scope (403 otherwise).
func (s *Service) DeleteCompanyHoliday(ctx context.Context, c Caller, id uuid.UUID) error {
	f := c.Subject.Filter(rbac.SettingsAttendanceLeave)
	v := settingsVisibility(f)
	return s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		r, err := q.GetCompanyHoliday(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(companyHolidayNotFound)
		}
		if err != nil {
			return wrap("get company holiday", err)
		}
		if r.EntityID == nil {
			if !f.All {
				return httpapi.NewForbiddenError("Libur untuk semua entitas hanya bisa dihapus Super Admin.")
			}
		} else {
			ok, err := v.sees(ctx, q, *r.EntityID)
			if err != nil {
				return wrap("check entity", err)
			}
			if !ok {
				return httpapi.NewNotFoundError(companyHolidayNotFound)
			}
			if !f.CoversEntity(*r.EntityID) {
				return httpapi.NewForbiddenError("Libur entitas ini hanya bisa dihapus admin yang lingkup datanya mencakup seluruh entitas.")
			}
		}
		if _, err := q.DeleteCompanyHoliday(ctx, id); err != nil {
			return wrap("delete company holiday", err)
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionCompanyHolidayDelete, EntityType: "company_holiday", EntityID: id,
			Before: companyHolidaySnapshot(companyHolidayOut(r)),
		})
	})
}

func companyHolidayOut(r attendancedb.GetCompanyHolidayRow) httpapi.CompanyHoliday {
	return httpapi.CompanyHoliday{
		ID: r.ID, Date: openapi_types.Date{Time: r.Date}, Name: r.Name, EntityID: r.EntityID, EntityName: r.EntityName,
	}
}

func companyHolidaySnapshot(h httpapi.CompanyHoliday) map[string]any {
	return map[string]any{"date": h.Date.Format(time.DateOnly), "name": h.Name, "entity_id": h.EntityID}
}
