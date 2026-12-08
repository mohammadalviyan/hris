package attendance

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/attendance/attendancedb"
	"github.com/mohammadalviyan/hris/backend/internal/attendance/consenttext"
	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Biometric consent and face enrollment (HRIS-015, T04). Face data is
// specific personal data under UU PDP (Law 27/2022):
//
//   - nothing is enrolled without an active consent to the current text
//     version, recorded with time, IP address and user agent;
//   - the photos are processed in memory and never stored; only the
//     provider's template is kept, sealed with fieldcrypt, and it never
//     leaves the server through the API;
//   - revoking the consent hard-deletes the template in the same
//     transaction, so face clock-in stops at once.
//
// Every operation acts on the caller's own linked employee
// (users.employee_id); rbac already refuses users without one.
const (
	consentKindBiometric = string(consenttext.Biometric)

	// faceAttemptLimit enrollment attempts per employee within
	// faceAttemptWindow minutes.
	faceAttemptLimit  = 10
	faceAttemptWindow = 60

	maxUserAgent = 512

	auditEntityConsent = "consent"
	auditEntityFace    = "face_enrollment"
)

var (
	errFaceOff = &httpapi.Error{
		Status: http.StatusServiceUnavailable,
		Type:   httpapi.ProblemTypeInternal,
		Title:  "Pendaftaran wajah belum tersedia",
		Detail: "Layanan pencocokan wajah belum dikonfigurasi. Hubungi admin sistem.",
	}
	errNeedConsent     = httpapi.NewConflictError("Setujui pemrosesan data biometrik lebih dulu sebelum mendaftarkan wajah.")
	errNoActiveConsent = httpapi.NewConflictError("Tidak ada persetujuan data biometrik yang aktif.")
	errConsentChanged  = httpapi.NewConflictError("Persetujuan data biometrik dicabut saat pendaftaran berjalan. Setujui lagi, lalu ulangi pendaftaran.")
)

// templateField is the fieldcrypt field of a template; the employee id is
// part of it, so a sealed template copied to another employee fails to
// open.
func templateField(employeeID uuid.UUID) string {
	return "face_enrollments.embedding:" + employeeID.String()
}

// selfEmployee is the caller's own employee. rbac.Authorize already
// refuses me.clock_in without one; this guards direct service calls.
func selfEmployee(c Caller) (uuid.UUID, error) {
	if c.Subject.EmployeeID == nil {
		return uuid.Nil, httpapi.NewForbiddenError(rbac.NotLinkedDetail)
	}
	return *c.Subject.EmployeeID, nil
}

// BiometricConsentText returns the text new consents must accept.
func (s *Service) BiometricConsentText() (httpapi.ConsentText, error) {
	t, err := consenttext.Current(consenttext.Biometric)
	if err != nil {
		return httpapi.ConsentText{}, wrap("consent text", err)
	}
	out := httpapi.ConsentText{
		Kind: httpapi.ConsentKind(t.Kind), Version: t.Version, Title: t.Title,
		EffectiveFrom: openapi_types.Date{Time: t.EffectiveFrom}, Agreement: t.Agreement,
		Sections: make([]httpapi.ConsentTextSection, 0, len(t.Sections)),
	}
	for _, sec := range t.Sections {
		out.Sections = append(out.Sections, httpapi.ConsentTextSection{Heading: sec.Heading, Paragraphs: sec.Paragraphs})
	}
	return out, nil
}

func currentBiometricVersion() (string, error) {
	t, err := consenttext.Current(consenttext.Biometric)
	if err != nil {
		return "", wrap("consent text", err)
	}
	return t.Version, nil
}

type consentRow struct {
	ID          uuid.UUID
	Kind        string
	TextVersion string
	GrantedAt   time.Time
	RevokedAt   *time.Time
}

func (r consentRow) out() httpapi.Consent {
	return httpapi.Consent{
		ID: r.ID, Kind: httpapi.ConsentKind(r.Kind), TextVersion: r.TextVersion,
		GrantedAt: r.GrantedAt, RevokedAt: r.RevokedAt,
	}
}

func (r consentRow) audit() map[string]any {
	m := map[string]any{"kind": r.Kind, "text_version": r.TextVersion, "granted_at": r.GrantedAt}
	if r.RevokedAt != nil {
		m["revoked_at"] = *r.RevokedAt
	}
	return m
}

// GrantConsent records the caller's consent to the current text version.
// created is false when an active consent already existed; it is returned
// unchanged.
func (s *Service) GrantConsent(ctx context.Context, c Caller, in httpapi.ConsentGrant) (out httpapi.Consent, created bool, err error) {
	emp, err := selfEmployee(c)
	if err != nil {
		return out, false, err
	}
	version, err := currentBiometricVersion()
	if err != nil {
		return out, false, err
	}
	if string(in.Kind) != consentKindBiometric {
		return out, false, invalid(fieldError("kind", httpapi.FieldCodeInvalidEnum, "Jenis persetujuan tidak dikenal."))
	}
	if !bool(in.Accepted) {
		return out, false, invalid(fieldError("accepted", httpapi.FieldCodeRequired, "Centang persetujuan untuk melanjutkan."))
	}
	err = s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		if active, err := q.GetActiveConsent(ctx, attendancedb.GetActiveConsentParams{EmployeeID: emp, Kind: consentKindBiometric}); err == nil {
			out = consentRow(active).out()
			return nil
		} else if !isNoRows(err) {
			return wrap("active consent", err)
		}
		if in.TextVersion != version {
			return invalid(fieldError("text_version", httpapi.FieldCodeInvalid,
				"Teks persetujuan sudah diperbarui. Muat ulang halaman dan baca teks terbaru."))
		}
		var ip = &c.IP
		if !c.IP.IsValid() {
			ip = nil
		}
		row, err := q.InsertConsent(ctx, attendancedb.InsertConsentParams{
			TenantID: c.Tenant.ID, EmployeeID: emp, Kind: consentKindBiometric, TextVersion: version,
			Ip: ip, UserAgent: userAgent(c.UserAgent), CreatedBy: c.createdBy(),
		})
		if isNoRows(err) {
			// A concurrent grant won; return its row.
			active, err := q.GetActiveConsent(ctx, attendancedb.GetActiveConsentParams{EmployeeID: emp, Kind: consentKindBiometric})
			if err != nil {
				return wrap("active consent", err)
			}
			out = consentRow(active).out()
			return nil
		}
		if err != nil {
			return wrap("insert consent", err)
		}
		created = true
		out = consentRow(row).out()
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionConsentGrant, EntityType: auditEntityConsent, EntityID: row.ID, EmployeeID: emp,
			After: consentRow(row).audit(),
		})
	})
	return out, created, err
}

func userAgent(ua string) *string {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return nil
	}
	if r := []rune(ua); len(r) > maxUserAgent {
		ua = string(r[:maxUserAgent])
	}
	return &ua
}

// RevokeBiometricConsent revokes the caller's active consent and, in the
// same transaction, deletes the face template (a hard delete). A copy the
// provider keeps is deleted after the commit.
func (s *Service) RevokeBiometricConsent(ctx context.Context, c Caller) (httpapi.Consent, error) {
	var out httpapi.Consent
	emp, err := selfEmployee(c)
	if err != nil {
		return out, err
	}
	var removed *attendancedb.DeleteFaceEnrollmentRow
	err = s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		active, err := q.LockActiveConsent(ctx, attendancedb.LockActiveConsentParams{EmployeeID: emp, Kind: consentKindBiometric})
		if isNoRows(err) {
			return errNoActiveConsent
		}
		if err != nil {
			return wrap("lock consent", err)
		}
		if r, err := q.DeleteFaceEnrollment(ctx, emp); err == nil {
			removed = &r
		} else if !isNoRows(err) {
			return wrap("delete face template", err)
		}
		row, err := q.RevokeConsent(ctx, active.ID)
		if err != nil {
			return wrap("revoke consent", err)
		}
		out = consentRow(row).out()
		if err := writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionConsentRevoke, EntityType: auditEntityConsent, EntityID: row.ID, EmployeeID: emp,
			Before: consentRow(active).audit(), After: consentRow(row).audit(),
		}); err != nil {
			return err
		}
		if removed != nil {
			return writeAudit(ctx, tx, c, audit.Entry{
				Action: ActionFaceEnrollmentDelete, EntityType: auditEntityFace, EntityID: removed.ID, EmployeeID: emp,
				Before: map[string]any{"provider": removed.Provider}, After: map[string]any{"reason": "consent_revoked"},
			})
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if removed != nil {
		s.deleteProviderCopy(ctx, removed.Provider, removed.ProviderRef)
	}
	return out, nil
}

// deleteProviderCopy deletes the provider's own copy of a template whose
// row is already gone. A failure is logged, not returned: the template
// in this database is already deleted.
func (s *Service) deleteProviderCopy(ctx context.Context, provider string, ref *string) {
	if ref == nil || *ref == "" {
		return
	}
	if s.face == nil || s.face.Name() != provider {
		s.log.WarnContext(ctx, "face template copy at a provider that is not configured",
			slog.String("provider", provider))
		return
	}
	if err := s.face.Delete(context.WithoutCancel(ctx), *ref); err != nil {
		s.log.ErrorContext(ctx, "delete face template at provider", slog.String("provider", provider), slog.Any("error", err))
	}
}

// FacePhotos are the enrollment photos by pose, read from the request and
// never stored.
type FacePhotos map[facematch.Pose][]byte

// EnrollFace enrolls the caller's face from three photos, replacing a
// previous template. A rejected pose is a 422 whose problem carries the
// assessment of every pose (FaceEnrollmentProblem).
func (s *Service) EnrollFace(ctx context.Context, c Caller, photos FacePhotos) (httpapi.FaceEnrollmentResult, error) {
	var out httpapi.FaceEnrollmentResult
	emp, err := selfEmployee(c)
	if err != nil {
		return out, err
	}
	var missing []httpapi.FieldError
	images := make([]facematch.Image, 0, len(facematch.Poses))
	for _, p := range facematch.Poses {
		data, ok := photos[p]
		if !ok || len(data) == 0 {
			missing = append(missing, fieldError(string(p), httpapi.FieldCodeRequired, "Ambil foto pose ini."))
			continue
		}
		images = append(images, facematch.Image{Pose: p, Data: data})
	}
	if len(missing) > 0 {
		return out, invalid(missing...)
	}
	if s.face == nil || s.keys == nil {
		return out, errFaceOff
	}

	// 1. Consent and rate limit, committed before the provider runs so a
	// slow provider holds no lock and a failed attempt still counts.
	var consentID uuid.UUID
	err = s.inTx(ctx, c, func(_ pgx.Tx, q *attendancedb.Queries) error {
		active, err := q.LockActiveConsent(ctx, attendancedb.LockActiveConsentParams{EmployeeID: emp, Kind: consentKindBiometric})
		if isNoRows(err) {
			return errNeedConsent
		}
		if err != nil {
			return wrap("lock consent", err)
		}
		consentID = active.ID
		if err := q.DeleteExpiredFaceAttempts(ctx, attendancedb.DeleteExpiredFaceAttemptsParams{EmployeeID: emp, WindowMinutes: faceAttemptWindow}); err != nil {
			return wrap("expire attempts", err)
		}
		attempts, err := q.ListFaceAttempts(ctx, attendancedb.ListFaceAttemptsParams{EmployeeID: emp, WindowMinutes: faceAttemptWindow})
		if err != nil {
			return wrap("count attempts", err)
		}
		if len(attempts) >= faceAttemptLimit {
			now, err := q.DBNow(ctx)
			if err != nil {
				return wrap("now", err)
			}
			wait := attempts[0].Add(faceAttemptWindow * time.Minute).Sub(now)
			return httpapi.NewTooManyRequestsError(
				fmt.Sprintf("Batas %d percobaan pendaftaran wajah per jam tercapai. Coba lagi beberapa saat lagi.", faceAttemptLimit), wait)
		}
		if err := q.InsertFaceAttempt(ctx, attendancedb.InsertFaceAttemptParams{TenantID: c.Tenant.ID, EmployeeID: emp}); err != nil {
			return wrap("record attempt", err)
		}
		return nil
	})
	if err != nil {
		return out, err
	}

	// 2. The provider assesses the photos in memory.
	en, err := s.face.Enroll(ctx, images)
	if err != nil {
		return out, wrap("face enroll", err)
	}
	out.Poses = posesOut(en.Poses)
	if !en.Accepted() {
		return out, rejectedPoses(out.Poses)
	}
	cleanupRef := en.Ref

	// 3. Store the sealed template under the same, still active consent.
	var replaced *attendancedb.DeleteFaceEnrollmentRow
	err = s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		active, err := q.LockActiveConsent(ctx, attendancedb.LockActiveConsentParams{EmployeeID: emp, Kind: consentKindBiometric})
		if isNoRows(err) || (err == nil && active.ID != consentID) {
			return errConsentChanged
		}
		if err != nil {
			return wrap("lock consent", err)
		}
		cipher, err := s.keys.ForTenant(ctx, tx, c.Tenant.ID)
		if err != nil {
			return wrap("tenant key", err)
		}
		sealed, err := cipher.Seal(templateField(emp), en.Template)
		if err != nil {
			return wrap("seal template", err)
		}
		if r, err := q.DeleteFaceEnrollment(ctx, emp); err == nil {
			replaced = &r
		} else if !isNoRows(err) {
			return wrap("delete previous template", err)
		}
		var ref *string
		if en.Ref != "" {
			ref = &en.Ref
		}
		row, err := q.InsertFaceEnrollment(ctx, attendancedb.InsertFaceEnrollmentParams{
			TenantID: c.Tenant.ID, EmployeeID: emp, ConsentID: consentID, Embedding: sealed,
			Provider: s.face.Name(), ProviderRef: ref, QualityScore: int16(en.Quality), //nolint:gosec // quality is 0-100.
			CreatedBy: c.createdBy(),
		})
		if err != nil {
			return wrap("insert face template", err)
		}
		action := ActionFaceEnrollmentCreate
		if replaced != nil {
			action = ActionFaceEnrollmentReplace
		}
		if err := writeAudit(ctx, tx, c, audit.Entry{
			Action: action, EntityType: auditEntityFace, EntityID: row.ID, EmployeeID: emp,
			After: map[string]any{"provider": s.face.Name(), "quality_score": en.Quality, "consent_id": consentID},
		}); err != nil {
			return err
		}
		out.Status, err = s.faceStatus(ctx, q, emp)
		return err
	})
	if err != nil {
		if cleanupRef != "" {
			s.deleteProviderCopy(ctx, s.face.Name(), &cleanupRef)
		}
		return out, err
	}
	out.Replaced = replaced != nil
	if replaced != nil {
		s.deleteProviderCopy(ctx, replaced.Provider, replaced.ProviderRef)
	}
	return out, nil
}

func posesOut(in []facematch.PoseResult) []httpapi.FacePose {
	out := make([]httpapi.FacePose, 0, len(in))
	for _, p := range in {
		fp := httpapi.FacePose{Pose: httpapi.FacePoseCode(p.Pose), Accepted: p.Accepted(), Issues: []httpapi.FaceIssueCode{}}
		if p.Quality != nil {
			q := int32(*p.Quality) //nolint:gosec // quality is 0-100.
			fp.Quality = &q
		}
		for _, is := range p.Issues {
			fp.Issues = append(fp.Issues, httpapi.FaceIssueCode(is))
		}
		out = append(out, fp)
	}
	return out
}

// faceIssueMessages are the Indonesian messages of each issue, for
// errors[] of the 422.
var faceIssueMessages = map[httpapi.FaceIssueCode]string{
	httpapi.FaceIssueCodeTooLarge:        "Foto lebih dari 2 MB.",
	httpapi.FaceIssueCodeInvalidFormat:   "Foto harus JPEG, PNG, atau WebP.",
	httpapi.FaceIssueCodeTooSmall:        "Resolusi foto terlalu kecil.",
	httpapi.FaceIssueCodeTooDark:         "Foto terlalu gelap. Cari tempat yang lebih terang.",
	httpapi.FaceIssueCodeTooBright:       "Foto terlalu terang. Hindari cahaya langsung dari belakang atau depan.",
	httpapi.FaceIssueCodeBlurry:          "Foto buram. Tahan kamera tetap diam.",
	httpapi.FaceIssueCodeNoFace:          "Wajah tidak terdeteksi.",
	httpapi.FaceIssueCodeMultipleFaces:   "Ada lebih dari satu wajah di foto.",
	httpapi.FaceIssueCodeFaceTooSmall:    "Wajah terlalu jauh dari kamera.",
	httpapi.FaceIssueCodeFaceNotCentered: "Posisikan wajah di tengah bingkai.",
	httpapi.FaceIssueCodeWrongPose:       "Arah wajah tidak sesuai pose.",
	httpapi.FaceIssueCodeDifferentPerson: "Wajah berbeda dengan foto depan.",
}

// rejectedPoses is the 422 of a rejected enrollment: one field error per
// issue (field = pose) and the assessment of every pose as `poses`.
func rejectedPoses(poses []httpapi.FacePose) error {
	var fields []httpapi.FieldError
	for _, p := range poses {
		for _, is := range p.Issues {
			msg, ok := faceIssueMessages[is]
			if !ok {
				msg = "Foto belum memenuhi syarat."
			}
			fields = append(fields, fieldError(string(p.Pose), string(is), msg))
		}
	}
	e := httpapi.NewValidationError(fields...)
	e.Detail = "Ada foto yang belum memenuhi syarat. Ambil ulang pose yang ditandai."
	e.Extensions = map[string]any{"poses": poses}
	return e
}

// FaceEnrollmentStatus returns the caller's consent and enrollment state.
func (s *Service) FaceEnrollmentStatus(ctx context.Context, c Caller) (httpapi.FaceEnrollmentStatus, error) {
	var out httpapi.FaceEnrollmentStatus
	emp, err := selfEmployee(c)
	if err != nil {
		return out, err
	}
	err = s.inTx(ctx, c, func(_ pgx.Tx, q *attendancedb.Queries) error {
		out, err = s.faceStatus(ctx, q, emp)
		return err
	})
	return out, err
}

func (s *Service) faceStatus(ctx context.Context, q *attendancedb.Queries, emp uuid.UUID) (httpapi.FaceEnrollmentStatus, error) {
	version, err := currentBiometricVersion()
	if err != nil {
		return httpapi.FaceEnrollmentStatus{}, err
	}
	out := httpapi.FaceEnrollmentStatus{CurrentTextVersion: version}
	if active, err := q.GetActiveConsent(ctx, attendancedb.GetActiveConsentParams{EmployeeID: emp, Kind: consentKindBiometric}); err == nil {
		co := consentRow(active).out()
		out.Consent = &co
	} else if !isNoRows(err) {
		return out, wrap("active consent", err)
	}
	if fe, err := q.GetFaceEnrollment(ctx, emp); err == nil {
		qs := int32(fe.QualityScore)
		out.Enrolled, out.EnrolledAt, out.QualityScore = true, &fe.EnrolledAt, &qs
	} else if !isNoRows(err) {
		return out, wrap("face enrollment", err)
	}
	attempts, err := q.ListFaceAttempts(ctx, attendancedb.ListFaceAttemptsParams{EmployeeID: emp, WindowMinutes: faceAttemptWindow})
	if err != nil {
		return out, wrap("count attempts", err)
	}
	out.AttemptsRemaining = int32(max(0, faceAttemptLimit-len(attempts))) //nolint:gosec // at most 10.
	if out.AttemptsRemaining == 0 {
		reset := attempts[len(attempts)-faceAttemptLimit].Add(faceAttemptWindow * time.Minute)
		out.AttemptsResetAt = &reset
	}
	return out, nil
}

// FaceDirectory answers what other modules ask about face enrollment,
// inside the caller's tenant transaction (RLS applies): whether an
// employee can clock in with a face (HRIS-016) and whether the K02 header
// warns that it cannot (employee.FaceStatusSource). It never returns the
// template itself.
type FaceDirectory struct{}

// NewFaceDirectory returns the face directory.
func NewFaceDirectory() FaceDirectory { return FaceDirectory{} }

// FaceEnrolled reports whether the employee has a face template under an
// active biometric consent: the condition for face clock-in.
func (FaceDirectory) FaceEnrolled(ctx context.Context, tx pgx.Tx, employeeID uuid.UUID) (bool, error) {
	_, err := attendancedb.New(tx).GetFaceEnrollment(ctx, employeeID)
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, wrap("face enrolled", err)
	}
	return true, nil
}

// FaceMissing reports whether an employee working at branchID (nil: no
// current job) should enroll a face but has not: the branch policy
// requires a face, or the branch has no policy yet.
func (d FaceDirectory) FaceMissing(ctx context.Context, tx pgx.Tx, employeeID uuid.UUID, branchID *uuid.UUID) (bool, error) {
	if branchID == nil {
		return false, nil
	}
	required, err := attendancedb.New(tx).BranchRequiresFace(ctx, *branchID)
	if err != nil {
		return false, wrap("branch requires face", err)
	}
	if !required {
		return false, nil
	}
	enrolled, err := d.FaceEnrolled(ctx, tx, employeeID)
	return !enrolled, err
}

// FaceTemplate opens the employee's template for verification (HRIS-016):
// the provider that made it and the template, or ok = false without an
// active consent and template. The template must never be logged or
// returned.
func (s *Service) FaceTemplate(ctx context.Context, tx pgx.Tx, c Caller, employeeID uuid.UUID) (provider string, template []byte, ok bool, err error) {
	row, err := attendancedb.New(tx).GetFaceTemplate(ctx, employeeID)
	if isNoRows(err) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, wrap("face template", err)
	}
	if s.keys == nil {
		return "", nil, false, errFaceOff
	}
	cipher, err := s.keys.ForTenant(ctx, tx, c.Tenant.ID)
	if err != nil {
		return "", nil, false, wrap("tenant key", err)
	}
	plain, err := cipher.Open(templateField(employeeID), row.Embedding)
	if err != nil {
		return "", nil, false, wrap("open face template", err)
	}
	return row.Provider, plain, true, nil
}
