package attendance

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mohammadalviyan/hris/backend/internal/attendance/attendancedb"
	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

const scheduleNotFound = "Jadwal kerja tidak ditemukan."

// Bounds of a work schedule (WorkScheduleInput in the contract).
const (
	maxScheduleName    = 80
	maxBreakMinutes    = 240
	maxLateToleranceMn = 120
)

// scheduleRow is a work schedule with the number of policies using it.
type scheduleRow = attendancedb.GetWorkScheduleRow

// scheduleValues is a validated WorkScheduleInput.
type scheduleValues struct {
	name                 string
	days                 []int32
	start, end           pgtype.Time
	breakMin, toleranceM int32
}

// ListWorkSchedules returns every work schedule of the tenant.
func (s *Service) ListWorkSchedules(ctx context.Context, c Caller) ([]httpapi.WorkSchedule, error) {
	out := []httpapi.WorkSchedule{}
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *attendancedb.Queries) error {
		rows, err := q.ListWorkSchedules(ctx)
		if err != nil {
			return wrap("list work schedules", err)
		}
		for _, r := range rows {
			out = append(out, scheduleOut(scheduleRow(r)))
		}
		return nil
	})
	return out, err
}

// CreateWorkSchedule adds a work schedule.
func (s *Service) CreateWorkSchedule(ctx context.Context, c Caller, in httpapi.WorkScheduleInput) (httpapi.WorkSchedule, error) {
	v, err := validateSchedule(in)
	if err != nil {
		return httpapi.WorkSchedule{}, err
	}
	var out httpapi.WorkSchedule
	err = s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		id, err := q.CreateWorkSchedule(ctx, attendancedb.CreateWorkScheduleParams{
			TenantID: c.Tenant.ID, Name: v.name, DaysOfWeek: v.days, StartTime: v.start, EndTime: v.end,
			BreakMinutes: v.breakMin, LateToleranceMin: v.toleranceM, CreatedBy: c.createdBy(),
		})
		if err != nil {
			return scheduleWriteError(err)
		}
		r, err := q.GetWorkSchedule(ctx, id)
		if err != nil {
			return wrap("reload work schedule", err)
		}
		out = scheduleOut(r)
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionWorkScheduleCreate, EntityType: "work_schedule", EntityID: id, After: scheduleSnapshot(out),
		})
	})
	return out, err
}

// UpdateWorkSchedule replaces a work schedule. Attendance already recorded
// keeps its status; later calculations use the new values.
func (s *Service) UpdateWorkSchedule(ctx context.Context, c Caller, id uuid.UUID, in httpapi.WorkScheduleInput) (httpapi.WorkSchedule, error) {
	v, err := validateSchedule(in)
	if err != nil {
		return httpapi.WorkSchedule{}, err
	}
	var out httpapi.WorkSchedule
	err = s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		if _, err := q.LockWorkSchedule(ctx, id); isNoRows(err) {
			return httpapi.NewNotFoundError(scheduleNotFound)
		} else if err != nil {
			return wrap("lock work schedule", err)
		}
		before, err := q.GetWorkSchedule(ctx, id)
		if err != nil {
			return wrap("get work schedule", err)
		}
		if err := q.UpdateWorkSchedule(ctx, attendancedb.UpdateWorkScheduleParams{
			ID: id, Name: v.name, DaysOfWeek: v.days, StartTime: v.start, EndTime: v.end,
			BreakMinutes: v.breakMin, LateToleranceMin: v.toleranceM,
		}); err != nil {
			return scheduleWriteError(err)
		}
		r, err := q.GetWorkSchedule(ctx, id)
		if err != nil {
			return wrap("reload work schedule", err)
		}
		out = scheduleOut(r)
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionWorkScheduleUpdate, EntityType: "work_schedule", EntityID: id,
			Before: scheduleSnapshot(scheduleOut(before)), After: scheduleSnapshot(out),
		})
	})
	return out, err
}

// DeleteWorkSchedule removes a work schedule no attendance policy uses.
func (s *Service) DeleteWorkSchedule(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		cur, err := q.LockWorkSchedule(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(scheduleNotFound)
		}
		if err != nil {
			return wrap("lock work schedule", err)
		}
		n, err := q.CountPoliciesOfSchedule(ctx, id)
		if err != nil {
			return wrap("count policies of schedule", err)
		}
		if n > 0 {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Jadwal %s masih dipakai %d cabang. Ganti jadwal di kebijakan cabang itu sebelum menghapus.", cur.Name, n))
		}
		before, err := q.GetWorkSchedule(ctx, id)
		if err != nil {
			return wrap("get work schedule", err)
		}
		if _, err := q.DeleteWorkSchedule(ctx, id); err != nil {
			if isStillReferenced(err) {
				// A policy that started using the schedule after the count.
				return httpapi.NewConflictError("Jadwal " + cur.Name + " masih dipakai kebijakan cabang sehingga tidak bisa dihapus.")
			}
			return wrap("delete work schedule", err)
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionWorkScheduleDelete, EntityType: "work_schedule", EntityID: id,
			Before: scheduleSnapshot(scheduleOut(before)),
		})
	})
}

// validateSchedule checks the rules the contract cannot express and
// normalizes the input: trimmed name, sorted days without repeats.
func validateSchedule(in httpapi.WorkScheduleInput) (scheduleValues, error) {
	var errs []httpapi.FieldError
	v := scheduleValues{name: strings.TrimSpace(in.Name), breakMin: in.BreakMinutes, toleranceM: in.LateToleranceMin}
	switch {
	case v.name == "":
		errs = append(errs, required("name"))
	case len([]rune(v.name)) > maxScheduleName:
		errs = append(errs, fieldError("name", httpapi.FieldCodeTooLong, fmt.Sprintf("Paling banyak %d karakter.", maxScheduleName)))
	}

	v.days = slices.Clone(in.DaysOfWeek)
	slices.Sort(v.days)
	v.days = slices.Compact(v.days)
	if len(v.days) == 0 {
		errs = append(errs, fieldError("days_of_week", httpapi.FieldCodeRequired, "Pilih minimal satu hari kerja."))
	} else if v.days[0] < 1 || v.days[len(v.days)-1] > 7 {
		errs = append(errs, fieldError("days_of_week", httpapi.FieldCodeInvalid, "Hari kerja harus antara 1 (Senin) dan 7 (Minggu)."))
	}

	start, okStart := parseClock(in.StartTime)
	if !okStart {
		errs = append(errs, fieldError("start_time", httpapi.FieldCodeInvalidFormat, "Gunakan format JJ:MM, mis. 08:00."))
	}
	end, okEnd := parseClock(in.EndTime)
	if !okEnd {
		errs = append(errs, fieldError("end_time", httpapi.FieldCodeInvalidFormat, "Gunakan format JJ:MM, mis. 17:00."))
	}
	if okStart && okEnd && end <= start {
		errs = append(errs, fieldError("end_time", httpapi.FieldCodeInvalid,
			"Jam pulang harus setelah jam masuk. Shift yang melewati tengah malam belum didukung."))
	}

	switch {
	case in.BreakMinutes < 0 || in.BreakMinutes > maxBreakMinutes:
		errs = append(errs, fieldError("break_minutes", httpapi.FieldCodeInvalid, fmt.Sprintf("Istirahat antara 0 dan %d menit.", maxBreakMinutes)))
	case okStart && okEnd && end > start && time.Duration(in.BreakMinutes)*time.Minute >= end-start:
		errs = append(errs, fieldError("break_minutes", httpapi.FieldCodeInvalid, "Istirahat harus lebih pendek dari rentang jam kerja."))
	}
	if in.LateToleranceMin < 0 || in.LateToleranceMin > maxLateToleranceMn {
		errs = append(errs, fieldError("late_tolerance_min", httpapi.FieldCodeInvalid,
			fmt.Sprintf("Toleransi telat antara 0 dan %d menit.", maxLateToleranceMn)))
	}
	if len(errs) > 0 {
		return scheduleValues{}, invalid(errs...)
	}
	v.start = pgtype.Time{Microseconds: start.Microseconds(), Valid: true}
	v.end = pgtype.Time{Microseconds: end.Microseconds(), Valid: true}
	return v, nil
}

// parseClock reads "HH:MM" (24 hours) as the time since midnight.
func parseClock(s string) (time.Duration, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, true
}

// formatClock writes a time of day as "HH:MM".
func formatClock(t pgtype.Time) string {
	d := time.Duration(t.Microseconds) * time.Microsecond
	return fmt.Sprintf("%02d:%02d", int(d.Hours()), int(d.Minutes())%60)
}

func scheduleWriteError(err error) error {
	if code, constraint := pgError(err); code == sqlStateUniqueViolation && constraint == "work_schedules_name_key" {
		return invalid(fieldError("name", httpapi.FieldCodeDuplicate, "Nama jadwal sudah dipakai."))
	}
	return wrap("write work schedule", err)
}

func scheduleOut(r scheduleRow) httpapi.WorkSchedule {
	return httpapi.WorkSchedule{
		ID: r.ID, Name: r.Name, DaysOfWeek: r.DaysOfWeek, StartTime: formatClock(r.StartTime), EndTime: formatClock(r.EndTime),
		BreakMinutes: r.BreakMinutes, LateToleranceMin: r.LateToleranceMin, BranchCount: r.BranchCount,
	}
}

func scheduleSnapshot(w httpapi.WorkSchedule) map[string]any {
	return map[string]any{
		"name": w.Name, "days_of_week": w.DaysOfWeek, "start_time": w.StartTime, "end_time": w.EndTime,
		"break_minutes": w.BreakMinutes, "late_tolerance_min": w.LateToleranceMin,
	}
}
