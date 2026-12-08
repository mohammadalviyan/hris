package attendance

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/facematch/facematchtest"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// faceFixture is a tenant with one branch and employees whose own
// accounts (Self) call the face operations.
type faceFixture struct {
	*fixture
	entityID, branchID uuid.UUID
}

func newFaceFixture(t *testing.T) *faceFixture {
	t.Helper()
	f := newFixture(t)
	e := f.entity("PT Wajah")
	b := f.branch(e.ID, "Pusat", true)
	return &faceFixture{fixture: f, entityID: e.ID, branchID: b.ID}
}

// self is the signed-in caller linked to a new employee of the branch.
func (f *faceFixture) self() (Caller, uuid.UUID) {
	emp := f.employeeIn(f.entityID, f.branchID)
	c := f.caller([]string{string(rbac.Employee)}, nil, &emp)
	c.UserAgent = "Mozilla/5.0 (uji)"
	return c, emp
}

func goodPhotos() FacePhotos {
	return FacePhotos{
		facematch.PoseFront: facematchtest.Scene(0),
		facematch.PoseLeft:  facematchtest.Scene(-20),
		facematch.PoseRight: facematchtest.Scene(20),
	}
}

func (f *faceFixture) grant(c Caller) httpapi.Consent {
	f.t.Helper()
	out, _, err := f.svc.GrantConsent(f.ctx(), c, httpapi.ConsentGrant{Kind: httpapi.ConsentKindBiometric, TextVersion: "biometric-v1", Accepted: true})
	if err != nil {
		f.t.Fatalf("grant: %v", err)
	}
	return out
}

// ownerCount counts rows of the tenant as the schema owner, past any
// filter of the service.
func (f *faceFixture) ownerCount(sql string, args ...any) int {
	f.t.Helper()
	var n int
	err := platform.InTenantTx(f.ctx(), f.owner, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), sql, args...).Scan(&n)
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestBiometricConsentText(t *testing.T) {
	svc := NewService(nil)
	out, err := svc.BiometricConsentText()
	if err != nil {
		t.Fatal(err)
	}
	if out.Kind != httpapi.ConsentKindBiometric || out.Version != "biometric-v1" || out.Agreement == "" || len(out.Sections) < 4 {
		t.Errorf("text = %+v", out)
	}
	all := ""
	for _, s := range out.Sections {
		all += s.Heading + " " + strings.Join(s.Paragraphs, " ")
	}
	for _, want := range []string{"Indonesia", "verifikasi", "dicabut", "hubungan kerja"} {
		if !strings.Contains(all, want) {
			t.Errorf("text does not mention %q", want)
		}
	}
}

func TestGrantConsent(t *testing.T) {
	f := newFaceFixture(t)
	c, emp := f.self()
	c.IP = mustAddr("203.0.113.7")

	_, _, err := f.svc.GrantConsent(f.ctx(), c, httpapi.ConsentGrant{Kind: httpapi.ConsentKindBiometric, TextVersion: "biometric-v0", Accepted: true})
	wantField(t, err, "text_version", httpapi.FieldCodeInvalid)

	first, created, err := f.svc.GrantConsent(f.ctx(), c, httpapi.ConsentGrant{Kind: httpapi.ConsentKindBiometric, TextVersion: "biometric-v1", Accepted: true})
	if err != nil || !created || first.TextVersion != "biometric-v1" || first.RevokedAt != nil || first.GrantedAt.IsZero() {
		t.Fatalf("grant = %+v, %v, %v", first, created, err)
	}
	again, created, err := f.svc.GrantConsent(f.ctx(), c, httpapi.ConsentGrant{Kind: httpapi.ConsentKindBiometric, TextVersion: "biometric-v1", Accepted: true})
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("second grant = %+v, created %v, %v; want the same consent", again, created, err)
	}
	if n := f.auditCount(ActionConsentGrant, first.ID); n != 1 {
		t.Errorf("consent.grant audit entries = %d, want 1", n)
	}
	// Evidence: time, version, address and browser are stored.
	var ip, ua string
	err = platform.InTenantTx(f.ctx(), f.owner, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT host(ip), user_agent FROM consents WHERE id = $1 AND employee_id = $2", first.ID, emp).Scan(&ip, &ua)
	})
	if err != nil || ip != "203.0.113.7" || ua != "Mozilla/5.0 (uji)" {
		t.Errorf("stored ip, ua = %q, %q, %v", ip, ua, err)
	}
}

func TestEnrollNeedsConsent(t *testing.T) {
	f := newFaceFixture(t)
	c, emp := f.self()
	_, err := f.svc.EnrollFace(f.ctx(), c, goodPhotos())
	wantStatus(t, err, http.StatusConflict)
	if n := f.ownerCount("SELECT count(*) FROM face_enrollments WHERE employee_id = $1", emp); n != 0 {
		t.Errorf("templates = %d, want 0", n)
	}
	st, err := f.svc.FaceEnrollmentStatus(f.ctx(), c)
	if err != nil || st.Consent != nil || st.Enrolled || st.CurrentTextVersion != "biometric-v1" || st.AttemptsRemaining != faceAttemptLimit {
		t.Errorf("status = %+v, %v", st, err)
	}

	// A missing pose is a 422 before anything else.
	photos := goodPhotos()
	delete(photos, facematch.PoseLeft)
	_, err = f.svc.EnrollFace(f.ctx(), c, photos)
	wantField(t, err, "left", httpapi.FieldCodeRequired)
}

func TestEnrollStoresEncryptedTemplateOnly(t *testing.T) {
	f := newFaceFixture(t)
	c, emp := f.self()
	consent := f.grant(c)

	res, err := f.svc.EnrollFace(f.ctx(), c, goodPhotos())
	if err != nil {
		t.Fatal(err)
	}
	if res.Replaced || len(res.Poses) != 3 || !res.Status.Enrolled || res.Status.QualityScore == nil ||
		res.Status.Consent == nil || res.Status.Consent.ID != consent.ID || res.Status.AttemptsRemaining != faceAttemptLimit-1 {
		t.Fatalf("result = %+v", res)
	}
	for i, p := range res.Poses {
		if p.Pose != httpapi.FacePoseCode(facematch.Poses[i]) || !p.Accepted || p.Quality == nil || len(p.Issues) != 0 {
			t.Errorf("pose %d = %+v", i, p)
		}
	}
	// The response carries no template.
	if b, _ := json.Marshal(res); bytes.Contains(b, []byte("embedding")) || bytes.Contains(b, []byte("template")) {
		t.Errorf("response leaks the template: %s", b)
	}

	// At rest the template is sealed: the stored bytes differ from the
	// provider's template, and only the service can open it.
	plain, err := facematch.NewFake().Enroll(f.ctx(), []facematch.Image{
		{Pose: facematch.PoseFront, Data: facematchtest.Scene(0)},
		{Pose: facematch.PoseLeft, Data: facematchtest.Scene(-20)},
		{Pose: facematch.PoseRight, Data: facematchtest.Scene(20)},
	})
	if err != nil {
		t.Fatal(err)
	}
	var stored []byte
	var provider string
	err = platform.InTenantTx(f.ctx(), f.owner, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT embedding, provider FROM face_enrollments WHERE employee_id = $1", emp).Scan(&stored, &provider)
	})
	if err != nil {
		t.Fatal(err)
	}
	if provider != facematch.ProviderFake || bytes.Equal(stored, plain.Template) || bytes.Contains(stored, plain.Template[1:]) {
		t.Errorf("stored template is not sealed: provider %s, %x", provider, stored)
	}
	var opened []byte
	var ok bool
	f.tx(func(tx pgx.Tx) error {
		_, opened, ok, err = f.svc.FaceTemplate(f.ctx(), tx, c, emp)
		return err
	})
	if !ok || !bytes.Equal(opened, plain.Template) {
		t.Errorf("FaceTemplate = %x, %v; want the provider template", opened, ok)
	}

	// The photos are not stored anywhere: no bytea column of the database
	// holds a piece of any photo, and the audit entries name no image.
	for pose, photo := range goodPhotos() {
		chunk := photo[len(photo)/2 : len(photo)/2+64]
		if where := f.bytesStoredIn(chunk); len(where) > 0 {
			t.Errorf("photo %s found in %v", pose, where)
		}
	}
	if n := f.ownerCount(`SELECT count(*) FROM audit_logs WHERE employee_id = $1 AND action LIKE 'face_enrollment.%'
		AND (after::text ILIKE '%embedding%' OR after::text ILIKE '%template%' OR after::text ILIKE '%photo%')`, emp); n != 0 {
		t.Errorf("audit entries with image data = %d", n)
	}
	enrolled := f.ownerCount("SELECT count(*) FROM audit_logs WHERE action = $1 AND employee_id = $2", ActionFaceEnrollmentCreate, emp)
	if enrolled != 1 {
		t.Errorf("face_enrollment.create entries = %d, want 1", enrolled)
	}

	// Enrolling again replaces the template.
	res, err = f.svc.EnrollFace(f.ctx(), c, goodPhotos())
	if err != nil || !res.Replaced {
		t.Fatalf("re-enroll = %+v, %v", res, err)
	}
	if n := f.ownerCount("SELECT count(*) FROM face_enrollments WHERE employee_id = $1", emp); n != 1 {
		t.Errorf("templates after re-enroll = %d, want 1", n)
	}
	if n := f.ownerCount("SELECT count(*) FROM audit_logs WHERE action = $1 AND employee_id = $2", ActionFaceEnrollmentReplace, emp); n != 1 {
		t.Errorf("face_enrollment.replace entries = %d, want 1", n)
	}
}

// bytesStoredIn lists the tenant's bytea columns holding needle.
func (f *faceFixture) bytesStoredIn(needle []byte) []string {
	f.t.Helper()
	var where []string
	err := platform.InTenantTx(f.ctx(), f.owner, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		rows, err := tx.Query(f.ctx(), `SELECT table_name, column_name FROM information_schema.columns
			WHERE table_schema = 'public' AND data_type = 'bytea'`)
		if err != nil {
			return err
		}
		cols, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([2]string, error) {
			var c [2]string
			return c, r.Scan(&c[0], &c[1])
		})
		if err != nil {
			return err
		}
		for _, c := range cols {
			var n int
			q := "SELECT count(*) FROM " + pgx.Identifier{c[0]}.Sanitize() + " WHERE position($1::bytea IN " + pgx.Identifier{c[1]}.Sanitize() + ") > 0"
			if err := tx.QueryRow(f.ctx(), q, needle).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				where = append(where, c[0]+"."+c[1])
			}
		}
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return where
}

func TestEnrollRejectsPoorPhotos(t *testing.T) {
	f := newFaceFixture(t)
	c, emp := f.self()
	f.grant(c)
	photos := goodPhotos()
	photos[facematch.PoseLeft] = facematchtest.Dark()
	photos[facematch.PoseRight] = facematchtest.Other()

	_, err := f.svc.EnrollFace(f.ctx(), c, photos)
	wantField(t, err, "left", string(httpapi.FaceIssueCodeTooDark))
	wantField(t, err, "right", string(httpapi.FaceIssueCodeDifferentPerson))
	he := asError(t, err, http.StatusUnprocessableEntity)
	poses, ok := he.Extensions["poses"].([]httpapi.FacePose)
	if !ok || len(poses) != 3 || !poses[0].Accepted || poses[1].Accepted || poses[2].Accepted || poses[1].Quality == nil {
		t.Fatalf("poses = %+v", he.Extensions["poses"])
	}
	if n := f.ownerCount("SELECT count(*) FROM face_enrollments WHERE employee_id = $1", emp); n != 0 {
		t.Errorf("templates after a rejected enrollment = %d, want 0", n)
	}
	st, err := f.svc.FaceEnrollmentStatus(f.ctx(), c)
	if err != nil || st.Enrolled || st.AttemptsRemaining != faceAttemptLimit-1 {
		t.Errorf("status = %+v, %v; want not enrolled with one attempt used", st, err)
	}
}

func TestEnrollRateLimit(t *testing.T) {
	f := newFaceFixture(t)
	c, emp := f.self()
	f.grant(c)
	err := platform.InTenantTx(f.ctx(), f.owner, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		// One attempt outside the window, ten inside it.
		if _, err := tx.Exec(f.ctx(), `INSERT INTO face_enrollment_attempts (tenant_id, employee_id, attempted_at)
			VALUES ($1, $2, now() - interval '2 hours')`, f.tenant.ID, emp); err != nil {
			return err
		}
		_, err := tx.Exec(f.ctx(), `INSERT INTO face_enrollment_attempts (tenant_id, employee_id, attempted_at)
			SELECT $1, $2, now() - make_interval(mins => 50 - g) FROM generate_series(1, 10) g`, f.tenant.ID, emp)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.EnrollFace(f.ctx(), c, goodPhotos())
	he := asError(t, err, http.StatusTooManyRequests)
	if he.Type != httpapi.ProblemTypeTooManyRequests || he.Header.Get("Retry-After") == "" {
		t.Errorf("problem = %+v", he)
	}
	st, err := f.svc.FaceEnrollmentStatus(f.ctx(), c)
	if err != nil || st.AttemptsRemaining != 0 || st.AttemptsResetAt == nil {
		t.Errorf("status = %+v, %v; want no attempts left with a reset time", st, err)
	}
	// The refused attempt is not counted.
	if n := f.ownerCount("SELECT count(*) FROM face_enrollment_attempts WHERE employee_id = $1 AND attempted_at > now() - interval '1 hour'", emp); n != 10 {
		t.Errorf("attempts in the window = %d, want 10", n)
	}
}

func TestRevokeDeletesTemplate(t *testing.T) {
	f := newFaceFixture(t)
	c, emp := f.self()
	consent := f.grant(c)
	if _, err := f.svc.EnrollFace(f.ctx(), c, goodPhotos()); err != nil {
		t.Fatal(err)
	}
	dir := NewFaceDirectory()
	enrolled := func() bool {
		var ok bool
		f.tx(func(tx pgx.Tx) (err error) {
			ok, err = dir.FaceEnrolled(f.ctx(), tx, emp)
			return err
		})
		return ok
	}
	if !enrolled() {
		t.Fatal("FaceEnrolled = false after enrollment")
	}

	revoked, err := f.svc.RevokeBiometricConsent(f.ctx(), c)
	if err != nil || revoked.ID != consent.ID || revoked.RevokedAt == nil {
		t.Fatalf("revoke = %+v, %v", revoked, err)
	}
	// Hard delete: no row left, not a flag.
	if n := f.ownerCount("SELECT count(*) FROM face_enrollments WHERE employee_id = $1", emp); n != 0 {
		t.Errorf("templates after revoke = %d, want 0", n)
	}
	if enrolled() {
		t.Error("FaceEnrolled = true after revoke")
	}
	st, err := f.svc.FaceEnrollmentStatus(f.ctx(), c)
	if err != nil || st.Enrolled || st.Consent != nil {
		t.Errorf("status after revoke = %+v, %v", st, err)
	}
	if f.auditCount(ActionConsentRevoke, consent.ID) != 1 ||
		f.ownerCount("SELECT count(*) FROM audit_logs WHERE action = $1 AND employee_id = $2", ActionFaceEnrollmentDelete, emp) != 1 {
		t.Error("revoke and template delete are not both audited")
	}
	// The consent row stays as evidence.
	if n := f.ownerCount("SELECT count(*) FROM consents WHERE id = $1 AND revoked_at IS NOT NULL", consent.ID); n != 1 {
		t.Errorf("revoked consent rows = %d, want 1", n)
	}

	_, err = f.svc.RevokeBiometricConsent(f.ctx(), c)
	wantStatus(t, err, http.StatusConflict)
	_, err = f.svc.EnrollFace(f.ctx(), c, goodPhotos())
	wantStatus(t, err, http.StatusConflict)

	// Consenting again starts a new consent; enrolling works again.
	again := f.grant(c)
	if again.ID == consent.ID {
		t.Error("a new grant reused the revoked consent")
	}
	if _, err := f.svc.EnrollFace(f.ctx(), c, goodPhotos()); err != nil {
		t.Fatal(err)
	}
}

func TestFaceSelfOnly(t *testing.T) {
	f := newFaceFixture(t)
	a, empA := f.self()
	b, _ := f.self()
	f.grant(a)
	if _, err := f.svc.EnrollFace(f.ctx(), a, goodPhotos()); err != nil {
		t.Fatal(err)
	}
	// B sees only B's own state.
	st, err := f.svc.FaceEnrollmentStatus(f.ctx(), b)
	if err != nil || st.Enrolled || st.Consent != nil {
		t.Errorf("B status = %+v, %v; want B's own (empty) state", st, err)
	}
	// B revoking touches nothing of A.
	_, err = f.svc.RevokeBiometricConsent(f.ctx(), b)
	wantStatus(t, err, http.StatusConflict)
	if n := f.ownerCount("SELECT count(*) FROM face_enrollments WHERE employee_id = $1", empA); n != 1 {
		t.Errorf("A's templates = %d, want 1", n)
	}

	// A user without a linked employee gets 403 from every operation.
	unlinked := f.superAdmin()
	_, _, err = f.svc.GrantConsent(f.ctx(), unlinked, httpapi.ConsentGrant{Kind: httpapi.ConsentKindBiometric, TextVersion: "biometric-v1", Accepted: true})
	if he := asError(t, err, http.StatusForbidden); he.Detail != rbac.NotLinkedDetail {
		t.Errorf("detail = %q", he.Detail)
	}
	_, err = f.svc.EnrollFace(f.ctx(), unlinked, goodPhotos())
	wantStatus(t, err, http.StatusForbidden)
	_, err = f.svc.RevokeBiometricConsent(f.ctx(), unlinked)
	wantStatus(t, err, http.StatusForbidden)
	_, err = f.svc.FaceEnrollmentStatus(f.ctx(), unlinked)
	wantStatus(t, err, http.StatusForbidden)

	// The operations need me.clock_in, which only Self holds.
	for _, op := range []string{"GetBiometricConsentText", "GrantConsent", "RevokeBiometricConsent", "CreateFaceEnrollment", "GetFaceEnrollmentStatus"} {
		rule := rbac.RuleFor(op)
		if !slices.Equal(rule.Permissions(), []rbac.Permission{rbac.MeClockIn}) || rule.Allows(unlinked.Subject) || !rule.Allows(a.Subject) {
			t.Errorf("%s rule = %+v", op, rule.Permissions())
		}
	}
}

func TestFaceOffWithoutProvider(t *testing.T) {
	f := newFaceFixture(t)
	c, _ := f.self()
	f.grant(c)
	svc := NewService(f.app)
	_, err := svc.EnrollFace(f.ctx(), c, goodPhotos())
	wantStatus(t, err, http.StatusServiceUnavailable)
}

func TestFaceMissingWarning(t *testing.T) {
	f := newFaceFixture(t)
	c, emp := f.self()
	dir := NewFaceDirectory()
	missing := func(branch *uuid.UUID) bool {
		var m bool
		f.tx(func(tx pgx.Tx) (err error) {
			m, err = dir.FaceMissing(f.ctx(), tx, emp, branch)
			return err
		})
		return m
	}
	// No policy yet: a face is expected.
	if !missing(&f.branchID) {
		t.Error("branch without policy: want missing")
	}
	if missing(nil) {
		t.Error("no current job: want not missing")
	}
	// A policy without face: no warning.
	sched := f.schedule("Kantor")
	if _, err := f.svc.SetBranchAttendancePolicy(f.ctx(), f.superAdmin(), f.branchID, httpapi.AttendancePolicyInput{
		ScheduleID: sched.ID, RequireFace: false,
	}); err != nil {
		t.Fatal(err)
	}
	if missing(&f.branchID) {
		t.Error("policy without face: want not missing")
	}
	if _, err := f.svc.SetBranchAttendancePolicy(f.ctx(), f.superAdmin(), f.branchID, httpapi.AttendancePolicyInput{
		ScheduleID: sched.ID, RequireFace: true,
	}); err != nil {
		t.Fatal(err)
	}
	if !missing(&f.branchID) {
		t.Error("policy with face, not enrolled: want missing")
	}
	f.grant(c)
	if _, err := f.svc.EnrollFace(f.ctx(), c, goodPhotos()); err != nil {
		t.Fatal(err)
	}
	if missing(&f.branchID) {
		t.Error("enrolled: want not missing")
	}
}

func mustAddr(s string) netip.Addr { return netip.MustParseAddr(s) }
