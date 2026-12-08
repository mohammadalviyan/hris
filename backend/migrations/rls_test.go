package migrations_test

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

// SQLSTATE 42501 insufficient_privilege: RLS WITH CHECK violations,
// missing grants and the audit_logs trigger all raise it.
const insufficientPrivilege = "42501"

// fixture maps a table name to the id of the row seeded in it.
type fixture map[string]uuid.UUID

// table describes one business table for the isolation tests.
type table struct {
	name string
	// insert adds a row for tenantID whose parents come from f (rows of the
	// same tenant) and returns its id.
	insert func(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, f fixture) (uuid.UUID, error)
	// readOnly tables refuse UPDATE and DELETE to hris_app entirely.
	readOnly bool
	// appCanInsert is false where hris_app may only read.
	appCanInsert bool
	// children are tables whose ON DELETE RESTRICT keys point at this one;
	// the unfiltered delete check empties them first (rolled back after).
	children []string
}

func insertReturningID(ctx context.Context, tx pgx.Tx, sql string, args ...any) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, sql, args...).Scan(&id)
	return id, err
}

func randomBytes() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}

// randomDay is a date between 2000 and the 2500s, for effective-dated rows
// whose date must not repeat per employee.
func randomDay() time.Time {
	b := randomBytes()
	n := int(b[0])<<16 | int(b[1])<<8 | int(b[2])
	return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n%200000)
}

// holidayDay is a date between 2000 and 2100, for company holidays whose
// date must not repeat per entity.
func holidayDay() time.Time {
	b := randomBytes()
	n := int(b[0])<<16 | int(b[1])<<8 | int(b[2])
	return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n%36500)
}

// employeeChildren are the tables that point at employees.
var employeeChildren = []string{
	"employee_jobs", "employment_contracts", "employee_family", "employee_tax_profiles", "employee_bpjs",
	"employee_bank_accounts", "employee_uploads", "employee_documents", "salary_assignments", "employee_drafts",
	"employee_import_rows", "consents", "face_enrollments", "face_enrollment_attempts",
}

// businessTables must list every table with a tenant_id column, in an order
// where parents come first. TestEveryTenantTableIsListed fails when a
// migration adds a tenant table without adding it here.
var businessTables = []table{
	{name: "entities", appCanInsert: true, children: []string{"employee_jobs", "branches", "company_holidays"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, "INSERT INTO entities (tenant_id, legal_name) VALUES ($1, 'PT Uji') RETURNING id", tid)
	}},
	{name: "users", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, "INSERT INTO users (tenant_id, email) VALUES ($1, $2) RETURNING id",
			tid, "u-"+uuid.NewString()+"@uji.test")
	}},
	{name: "roles", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		// Each tenant has one row per code; a second insert for the
		// cross-tenant attempt uses another code.
		return insertReturningID(ctx, tx, `INSERT INTO roles (tenant_id, code, name)
			SELECT $1, c, c FROM unnest(ARRAY['super_admin','hr_admin','payroll_admin','employee']) c
			WHERE NOT EXISTS (SELECT 1 FROM roles r WHERE r.tenant_id = $1 AND r.code = c)
			LIMIT 1 RETURNING id`, tid)
	}},
	{name: "user_recovery_codes", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, "INSERT INTO user_recovery_codes (tenant_id, user_id, code_hash) VALUES ($1, $2, $3) RETURNING id",
			tid, f["users"], randomBytes())
	}},
	{name: "user_roles", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// A fresh user per call, so a second insert does not hit the
		// unique (user, role) pair.
		return insertReturningID(ctx, tx, `WITH u AS (
				INSERT INTO users (tenant_id, email) VALUES ($1, $3) RETURNING id
			)
			INSERT INTO user_roles (tenant_id, user_id, role_id)
			SELECT $1, u.id, $2 FROM u RETURNING id`, tid, f["roles"], "ur-"+uuid.NewString()+"@uji.test")
	}},
	{name: "user_scopes", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, "INSERT INTO user_scopes (tenant_id, user_id, scope_type, scope_id) VALUES ($1, $2, 'entity', $3) RETURNING id",
			tid, f["users"], uuid.New())
	}},
	{name: "sessions", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		now := time.Now()
		return insertReturningID(ctx, tx, `INSERT INTO sessions (tenant_id, user_id, token_hash, idle_expires_at, absolute_expires_at)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, tid, f["users"], randomBytes(), now.Add(8*time.Hour), now.Add(7*24*time.Hour))
	}},
	{name: "user_tokens", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO user_tokens (tenant_id, user_id, kind, token_hash, expires_at)
			VALUES ($1, $2, 'invite', $3, $4) RETURNING id`, tid, f["users"], randomBytes(), time.Now().Add(time.Hour))
	}},
	{name: "tenant_keys", readOnly: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO tenant_keys (tenant_id, version, wrapped_key, master_key_id)
			VALUES ($1, (SELECT coalesce(max(version), 0) + 1 FROM tenant_keys WHERE tenant_id = $1), $2, 'test') RETURNING id`,
			tid, randomBytes())
	}},
	{name: "company_profiles", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		// One row per tenant: a second insert replaces the first.
		return insertReturningID(ctx, tx, `INSERT INTO company_profiles (tenant_id, display_name, timezone_default)
			VALUES ($1, 'PT Uji', 'Asia/Jakarta')
			ON CONFLICT (tenant_id) DO UPDATE SET display_name = excluded.display_name RETURNING id`, tid)
	}},
	{name: "branches", appCanInsert: true, children: []string{"employee_jobs"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO branches (tenant_id, entity_id, name, timezone, min_wage_region_code)
			VALUES ($1, $2, $3, 'Asia/Jakarta', 'ID-JB') RETURNING id`, tid, f["entities"], "Cabang "+uuid.NewString())
	}},
	{name: "departments", appCanInsert: true, children: []string{"employee_jobs", "positions"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, "INSERT INTO departments (tenant_id, name) VALUES ($1, $2) RETURNING id",
			tid, "Departemen "+uuid.NewString())
	}},
	{name: "positions", appCanInsert: true, children: []string{"employee_jobs"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, "INSERT INTO positions (tenant_id, department_id, name) VALUES ($1, $2, $3) RETURNING id",
			tid, f["departments"], "Jabatan "+uuid.NewString())
	}},
	{name: "grades", appCanInsert: true, children: []string{"employee_jobs"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, "INSERT INTO grades (tenant_id, name, salary_min) VALUES ($1, $2, $3) RETURNING id",
			tid, "G-"+uuid.NewString(), randomBytes())
	}},
	{name: "employees", appCanInsert: true, children: employeeChildren, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		n := uuid.NewString()[:8]
		return insertReturningID(ctx, tx, `INSERT INTO employees (tenant_id, employee_number, full_name, nik, nik_bidx, email, join_date)
			VALUES ($1, $2, 'Karyawan Uji', $3, $4, $5, '2026-01-01') RETURNING id`, tid, "E"+n, randomBytes(), randomBytes(), n+"@uji.id")
	}},
	{name: "employee_jobs", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employee_jobs
			(tenant_id, employee_id, effective_from, entity_id, branch_id, department_id, position_id, grade_id, work_pattern)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, '5_day') RETURNING id`,
			tid, f["employees"], randomDay(), f["entities"], f["branches"], f["departments"], f["positions"], f["grades"])
	}},
	{name: "employment_contracts", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employment_contracts (tenant_id, employee_id, type, start_date)
			VALUES ($1, $2, 'pkwtt', '2026-01-01') RETURNING id`, tid, f["employees"])
	}},
	{name: "employee_family", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employee_family (tenant_id, employee_id, name, relation)
			VALUES ($1, $2, 'Anak Uji', 'child') RETURNING id`, tid, f["employees"])
	}},
	{name: "employee_tax_profiles", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employee_tax_profiles (tenant_id, employee_id, effective_from, npwp, npwp_bidx, ptkp_status)
			VALUES ($1, $2, $3, $4, $5, 'TK/0') RETURNING id`, tid, f["employees"], randomDay(), randomBytes(), randomBytes())
	}},
	{name: "employee_bpjs", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// One row per employee: a second insert replaces the first.
		return insertReturningID(ctx, tx, `INSERT INTO employee_bpjs (tenant_id, employee_id, bpjs_tk_number)
			VALUES ($1, $2, '12345678901') ON CONFLICT (tenant_id, employee_id) DO UPDATE SET jp_enrolled = true RETURNING id`,
			tid, f["employees"])
	}},
	{name: "employee_bank_accounts", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employee_bank_accounts (tenant_id, employee_id, bank_code, account_number, account_name)
			VALUES ($1, $2, '014', $3, 'Karyawan Uji') RETURNING id`, tid, f["employees"], randomBytes())
	}},
	{name: "employee_uploads", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employee_uploads
			(tenant_id, employee_id, purpose, object_key, file_name, content_type, size_bytes, expires_at)
			VALUES ($1, $2, 'document', $3, 'ktp.pdf', 'application/pdf', 1, now() + interval '15 minutes') RETURNING id`,
			tid, f["employees"], "uji/"+uuid.NewString())
	}},
	{name: "employee_documents", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employee_documents (tenant_id, employee_id, type, object_key, file_name, content_type, size_bytes)
			VALUES ($1, $2, 'ktp', $3, 'ktp.pdf', 'application/pdf', 1) RETURNING id`, tid, f["employees"], "uji/"+uuid.NewString())
	}},
	{name: "salary_assignments", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO salary_assignments (tenant_id, employee_id, effective_from, base_salary)
			VALUES ($1, $2, $3, $4) RETURNING id`, tid, f["employees"], randomDay(), randomBytes())
	}},
	{name: "employee_drafts", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// An edit draft needs one row per owner and employee; an add draft
		// (employee_id NULL) may repeat.
		return insertReturningID(ctx, tx, `INSERT INTO employee_drafts (id, tenant_id, owner_user_id, step, payload, expires_at)
			VALUES (gen_random_uuid(), $1, $2, 1, $3, now() + interval '30 days') RETURNING id`, tid, f["users"], randomBytes())
	}},
	{name: "employee_imports", appCanInsert: true, children: []string{"employee_import_rows"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO employee_imports (id, tenant_id, owner_user_id, file_name, delimiter, headers, mapping, expires_at)
			VALUES (gen_random_uuid(), $1, $2, 'uji.csv', ',', '["Nama"]', '[null]', now() + interval '24 hours') RETURNING id`, tid, f["users"])
	}},
	{name: "employee_import_rows", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// One row per import and line: a random line keeps repeats apart.
		b := randomBytes()
		line := 2 + (int(b[0])<<8 | int(b[1]))
		return insertReturningID(ctx, tx, `INSERT INTO employee_import_rows (tenant_id, import_id, line, cells, status, employee_id)
			VALUES ($1, $2, $3, $4, 'created', $5) RETURNING id`, tid, f["employee_imports"], line, randomBytes(), f["employees"])
	}},
	{name: "work_schedules", appCanInsert: true, children: []string{"attendance_policies"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO work_schedules (tenant_id, name, days_of_week, start_time, end_time, break_minutes, late_tolerance_min)
			VALUES ($1, $2, '{1,2,3,4,5}', '08:00', '17:00', 60, 15) RETURNING id`, tid, "Jadwal "+uuid.NewString())
	}},
	{name: "attendance_policies", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// One policy per branch: a fresh branch per call.
		return insertReturningID(ctx, tx, `WITH b AS (
				INSERT INTO branches (tenant_id, entity_id, name, timezone) VALUES ($1, $2, $4, 'Asia/Jakarta') RETURNING id
			)
			INSERT INTO attendance_policies (tenant_id, branch_id, schedule_id, require_face, require_geofence, allow_outside_with_reason)
			SELECT $1, b.id, $3, true, false, false FROM b RETURNING id`, tid, f["entities"], f["work_schedules"], "Cabang "+uuid.NewString())
	}},
	{name: "company_holidays", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// One holiday per date and entity: a random date keeps repeats apart.
		return insertReturningID(ctx, tx, `INSERT INTO company_holidays (tenant_id, date, name, entity_id)
			VALUES ($1, $2, 'Libur Uji', $3) RETURNING id`, tid, holidayDay(), f["entities"])
	}},
	{name: "consents", appCanInsert: true, children: []string{"face_enrollments"}, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// One active consent per employee and kind: a revoked one may repeat.
		return insertReturningID(ctx, tx, `INSERT INTO consents (tenant_id, employee_id, kind, text_version, granted_at, revoked_at, ip, user_agent)
			VALUES ($1, $2, 'biometric', 'biometric-v1', now() - interval '1 day', now(), '192.0.2.1', 'uji') RETURNING id`, tid, f["employees"])
	}},
	{name: "face_enrollments", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		// One template per employee: a fresh employee per call.
		n := uuid.NewString()[:8]
		return insertReturningID(ctx, tx, `WITH e AS (
				INSERT INTO employees (tenant_id, employee_number, full_name, nik, nik_bidx, email, join_date)
				VALUES ($1, $2, 'Karyawan Wajah', $3, $4, $5, '2026-01-01') RETURNING id
			)
			INSERT INTO face_enrollments (tenant_id, employee_id, consent_id, embedding, provider, quality_score)
			SELECT $1, e.id, $6, $3, 'fake', 80 FROM e RETURNING id`,
			tid, "F"+n, randomBytes(), randomBytes(), n+"@wajah.id", f["consents"])
	}},
	{name: "face_enrollment_attempts", appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, f fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO face_enrollment_attempts (tenant_id, employee_id) VALUES ($1, $2) RETURNING id`,
			tid, f["employees"])
	}},
	{name: "audit_logs", readOnly: true, appCanInsert: true, insert: func(ctx context.Context, tx pgx.Tx, tid uuid.UUID, _ fixture) (uuid.UUID, error) {
		return insertReturningID(ctx, tx, `INSERT INTO audit_logs (tenant_id, action, entity_type, after)
			VALUES ($1, 'test.seed', 'test', '{"k": "v"}') RETURNING id`, tid)
	}},
}

// seed inserts one row in every business table for tenantID through the
// owner pool, inside that tenant's session.
func seed(t *testing.T, owner *pgxpool.Pool, tenantID uuid.UUID) fixture {
	t.Helper()
	f := fixture{}
	err := platform.InTenantTx(t.Context(), owner, platform.TenantSession{TenantID: tenantID}, pgx.TxOptions{},
		func(tx pgx.Tx) error {
			for _, tb := range businessTables {
				id, err := tb.insert(t.Context(), tx, tenantID, f)
				if err != nil {
					return errors.Join(errors.New("seed "+tb.name), err)
				}
				f[tb.name] = id
			}
			return nil
		})
	if err != nil {
		t.Fatalf("seed tenant %s: %v", tenantID, err)
	}
	return f
}

// inTx runs fn in a transaction of session s on the app pool and always
// rolls it back, so one check cannot change the fixtures of the next.
func inTx(ctx context.Context, t *testing.T, app *pgxpool.Pool, s *platform.TenantSession, fn func(tx pgx.Tx) error) error {
	t.Helper()
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if s != nil {
		if err := platform.SetTenantSession(ctx, tx, *s); err != nil {
			t.Fatalf("set session: %v", err)
		}
	}
	return fn(tx)
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func wantDenied(t *testing.T, what string, err error) {
	t.Helper()
	if got := sqlState(err); got != insufficientPrivilege {
		t.Errorf("%s: error = %v (SQLSTATE %q), want SQLSTATE %s", what, err, got, insufficientPrivilege)
	}
}

func execAffected(ctx context.Context, tx pgx.Tx, sql string, args ...any) (int64, error) {
	tag, err := tx.Exec(ctx, sql, args...)
	return tag.RowsAffected(), err
}

// TestTenantIsolation is the HRIS-003 invariant: a session of tenant A can
// neither read nor write rows of tenant B in any business table, also with
// queries that have no tenant_id filter. It runs as hris_app.
func TestTenantIsolation(t *testing.T) {
	app, owner := dbtest.Open(t)
	tenantA, _ := dbtest.NewTenant(t, owner)
	tenantB, _ := dbtest.NewTenant(t, owner)
	rowsA := seed(t, owner, tenantA)
	rowsB := seed(t, owner, tenantB)
	sessionA := &platform.TenantSession{TenantID: tenantA}
	ctx := t.Context()

	for _, tb := range businessTables {
		t.Run(tb.name, func(t *testing.T) {
			idA, idB := rowsA[tb.name], rowsB[tb.name]

			// Reads without any filter see only tenant A.
			_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, "SELECT tenant_id FROM "+tb.name)
				if err != nil {
					t.Fatalf("select all: %v", err)
				}
				tenants, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
				if err != nil {
					t.Fatalf("collect: %v", err)
				}
				if len(tenants) == 0 {
					t.Error("select all: tenant A sees none of its own rows")
				}
				for _, got := range tenants {
					if got != tenantA {
						t.Fatalf("select all: saw a row of tenant %s", got)
					}
				}
				var n int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+tb.name+" WHERE id = $1 OR tenant_id = $2", idB, tenantB).Scan(&n); err != nil {
					t.Fatalf("select B: %v", err)
				}
				if n != 0 {
					t.Errorf("select by B's id or tenant_id: %d rows, want 0", n)
				}
				return nil
			})

			// Writes aimed at B's row change nothing or are refused.
			if tb.readOnly {
				_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, "UPDATE "+tb.name+" SET tenant_id = tenant_id WHERE id = $1", idA)
					wantDenied(t, "update own row of read-only table", err)
					return nil
				})
				_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, "DELETE FROM "+tb.name)
					wantDenied(t, "delete from read-only table", err)
					return nil
				})
			} else {
				_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
					for _, q := range []string{
						"UPDATE " + tb.name + " SET tenant_id = tenant_id WHERE id = $1",
						"DELETE FROM " + tb.name + " WHERE id = $1",
					} {
						n, err := execAffected(ctx, tx, q, idB)
						if err != nil || n != 0 {
							t.Errorf("%q on B's row: %d rows, %v; want 0 rows", q, n, err)
						}
					}
					// Unfiltered writes only reach tenant A's rows.
					var visible int64
					if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+tb.name).Scan(&visible); err != nil {
						t.Fatalf("count: %v", err)
					}
					n, err := execAffected(ctx, tx, "UPDATE "+tb.name+" SET tenant_id = tenant_id")
					if err != nil || n != visible {
						t.Errorf("unfiltered update: %d rows, %v; want %d (tenant A only)", n, err, visible)
					}
					return nil
				})
				_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, "UPDATE "+tb.name+" SET tenant_id = $1 WHERE id = $2", tenantB, idA)
					wantDenied(t, "move own row to tenant B", err)
					return nil
				})
				_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
					for _, child := range tb.children {
						if _, err := tx.Exec(ctx, "DELETE FROM "+child); err != nil {
							t.Fatalf("empty %s first: %v", child, err)
						}
					}
					n, err := execAffected(ctx, tx, "DELETE FROM "+tb.name)
					if err != nil || n == 0 {
						t.Errorf("unfiltered delete: %d rows, %v; want tenant A's rows only", n, err)
					}
					return nil
				})
			}

			// Inserting a row for tenant B is refused (RLS for tables the app
			// may insert into, the missing grant for the others).
			_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
				_, err := tb.insert(ctx, tx, tenantB, rowsB)
				wantDenied(t, "insert for tenant B", err)
				return nil
			})
			if tb.appCanInsert {
				_ = inTx(ctx, t, app, sessionA, func(tx pgx.Tx) error {
					if _, err := tb.insert(ctx, tx, tenantA, rowsA); err != nil {
						t.Errorf("insert for own tenant: %v", err)
					}
					return nil
				})
			}

			// Without a tenant session nothing is visible or writable.
			_ = inTx(ctx, t, app, nil, func(tx pgx.Tx) error {
				var n int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+tb.name).Scan(&n); err != nil {
					t.Fatalf("count without session: %v", err)
				}
				if n != 0 {
					t.Errorf("without session: %d rows visible, want 0", n)
				}
				_, err := tb.insert(ctx, tx, tenantA, rowsA)
				wantDenied(t, "insert without session", err)
				return nil
			})

			// Tenant B's row is still there, unchanged.
			var stillThere bool
			err := platform.InTenantTx(ctx, owner, platform.TenantSession{TenantID: tenantB}, pgx.TxOptions{}, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+tb.name+" WHERE id = $1 AND tenant_id = $2)", idB, tenantB).Scan(&stillThere)
			})
			if err != nil || !stillThere {
				t.Errorf("tenant B row after the attempts: exists = %v, %v", stillThere, err)
			}
		})
	}
}

// TestEveryTenantTableIsListed keeps businessTables complete and checks that
// every tenant table has RLS enabled, forced and a policy.
func TestEveryTenantTableIsListed(t *testing.T) {
	_, owner := dbtest.Open(t)
	rows, err := owner.Query(t.Context(), `
		SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity,
		       (SELECT count(*) FROM pg_policy p WHERE p.polrelid = c.oid)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		  AND EXISTS (SELECT 1 FROM pg_attribute a
		              WHERE a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped)
		ORDER BY c.relname`)
	if err != nil {
		t.Fatalf("query catalog: %v", err)
	}
	type info struct {
		name          string
		rls, forceRLS bool
		policies      int
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (info, error) {
		var i info
		err := r.Scan(&i.name, &i.rls, &i.forceRLS, &i.policies)
		return i, err
	})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}

	var listed []string
	for _, tb := range businessTables {
		listed = append(listed, tb.name)
	}
	var found []string
	for _, i := range got {
		found = append(found, i.name)
		if !i.rls || !i.forceRLS || i.policies == 0 {
			t.Errorf("%s: rls = %v, force = %v, policies = %d; want RLS enabled, forced, with a policy", i.name, i.rls, i.forceRLS, i.policies)
		}
	}
	slices.Sort(listed)
	if !slices.Equal(found, listed) {
		t.Errorf("tables with tenant_id = %v\nbusinessTables lists %v\nadd new tenant tables to businessTables", found, listed)
	}
}

// TestAppRole checks the application role cannot bypass RLS and may only
// read platform tables.
func TestAppRole(t *testing.T) {
	app, owner := dbtest.Open(t)
	ctx := t.Context()

	var super, bypass bool
	var owned int
	if err := app.QueryRow(ctx, `
		SELECT r.rolsuper, r.rolbypassrls,
		       (SELECT count(*) FROM pg_class c WHERE c.relowner = r.oid)
		FROM pg_roles r WHERE r.rolname = current_user`).Scan(&super, &bypass, &owned); err != nil {
		t.Fatalf("role attributes: %v", err)
	}
	if super || bypass || owned != 0 {
		t.Errorf("app role: superuser = %v, bypassrls = %v, owns %d relations; want false, false, 0", super, bypass, owned)
	}

	// Every table without tenant_id is a platform table; the app role may
	// read tenants and nothing else may be granted to it.
	rows, err := owner.Query(ctx, `
		SELECT c.relname,
		       has_table_privilege('hris_app', c.oid, 'SELECT'),
		       has_table_privilege('hris_app', c.oid, 'INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		  AND NOT EXISTS (SELECT 1 FROM pg_attribute a
		                  WHERE a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped)
		ORDER BY c.relname`)
	if err != nil {
		t.Fatalf("query platform tables: %v", err)
	}
	platformTables := map[string]bool{ // name: app may read
		"tenants": true, "min_wage_regions": true, "rule_min_wages": true, "holidays": true, "goose_db_version": false,
	}
	for rows.Next() {
		var name string
		var canRead, canWrite bool
		if err := rows.Scan(&name, &canRead, &canWrite); err != nil {
			t.Fatalf("scan: %v", err)
		}
		wantRead, known := platformTables[name]
		if !known {
			t.Errorf("table %s has no tenant_id and is not a known platform table", name)
			continue
		}
		if canRead != wantRead || canWrite {
			t.Errorf("%s: app can read = %v, write = %v; want read = %v, write = false", name, canRead, canWrite, wantRead)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}

	// And the writes really fail.
	tenantID, _ := dbtest.NewTenant(t, owner)
	for _, q := range []string{
		"INSERT INTO tenants (slug, name) VALUES ('" + dbtest.RandomSlug(t) + "', 'x')",
		"UPDATE tenants SET name = 'x' WHERE id = '" + tenantID.String() + "'",
		"DELETE FROM tenants WHERE id = '" + tenantID.String() + "'",
		"TRUNCATE tenants CASCADE",
		// holidays (HRIS-014) is filled by hrisctl as the owner only.
		"INSERT INTO holidays (date, name, type, source) VALUES ('2099-01-01', 'x', 'national', 'x')",
		"UPDATE holidays SET name = 'x'",
		"DELETE FROM holidays",
	} {
		_, err := app.Exec(ctx, q)
		wantDenied(t, q, err)
	}
}

// TestAuditLogAppendOnly checks UPDATE, DELETE and TRUNCATE on audit_logs
// fail for the app role and for the owner.
func TestAuditLogAppendOnly(t *testing.T) {
	app, owner := dbtest.Open(t)
	tenantID, _ := dbtest.NewTenant(t, owner)
	rows := seed(t, owner, tenantID)
	id := rows["audit_logs"]
	s := platform.TenantSession{TenantID: tenantID}

	for name, db := range map[string]*pgxpool.Pool{"app": app, "owner": owner} {
		for _, q := range []string{
			"UPDATE audit_logs SET action = 'test.changed' WHERE id = $1",
			"DELETE FROM audit_logs WHERE id = $1",
			"TRUNCATE audit_logs",
		} {
			err := platform.InTenantTx(t.Context(), db, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
				args := []any{id}
				if q == "TRUNCATE audit_logs" {
					args = nil
				}
				_, err := tx.Exec(t.Context(), q, args...)
				return err
			})
			wantDenied(t, name+": "+q, err)
		}
	}

	var action string
	if err := platform.InTenantTx(t.Context(), app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), "SELECT action FROM audit_logs WHERE id = $1", id).Scan(&action)
	}); err != nil || action != "test.seed" {
		t.Errorf("audit row after the attempts: action = %q, %v; want test.seed", action, err)
	}
}
