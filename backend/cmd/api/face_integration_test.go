package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/attendance"
	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/employee"
	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/facematch/facematchtest"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

func multipartPhotos(t *testing.T, parts map[string][]byte) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for name, data := range parts {
		w, err := mw.CreateFormFile(name, name+".png")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return mw.FormDataContentType(), b.Bytes()
}

// TestFaceEnrollmentOverHTTP drives T04 through the router: the contract
// validator, the per-operation body limit, rbac and the handlers.
func TestFaceEnrollmentOverHTTP(t *testing.T) {
	app, owner := dbtest.Open(t)
	master := make([]byte, fieldcrypt.KeySize)
	_, _ = rand.Read(master)
	wrapper, err := fieldcrypt.NewLocalWrapper("test:v1", master)
	if err != nil {
		t.Fatal(err)
	}
	keys := fieldcrypt.NewKeyring(wrapper)
	created, err := tenant.Create(t.Context(), owner, keys, tenant.CreateParams{
		Slug: dbtest.RandomSlug(t), Name: "PT Uji Wajah", AdminEmail: "admin@wajah.test",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ten := created.Tenant
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	authSvc := auth.NewService(app, keys, &mailer.Fake{}, &url.URL{Scheme: "http", Host: "localhost:5173"}, log)
	h, err := newRouter(log, tenant.NewResolver(app), "localhost", auth.NewHandler(authSvc), org.NewHandler(org.NewService(app, keys)),
		employee.NewHandler(employee.NewService(app, keys)),
		attendance.NewHandler(attendance.NewService(app, attendance.WithFaceMatch(keys, facematch.NewFake()))))
	if err != nil {
		t.Fatal(err)
	}

	// Two active accounts: Budi linked to an employee, Ani not linked.
	const password = "rahasia karyawan 26"
	hash, err := auth.HashPassword(password, auth.DefaultArgon2Params)
	if err != nil {
		t.Fatal(err)
	}
	err = platform.InTenantTx(t.Context(), app, ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		var emp uuid.UUID
		if err := tx.QueryRow(t.Context(), `INSERT INTO employees (tenant_id, employee_number, full_name, nik, nik_bidx, email, join_date)
			VALUES ($1, 'W001', 'Budi', $2, $2, 'budi@wajah.test', '2020-01-01') RETURNING id`, ten.ID, []byte(uuid.NewString())).Scan(&emp); err != nil {
			return err
		}
		for email, employeeID := range map[string]*uuid.UUID{"budi@wajah.test": &emp, "ani@wajah.test": nil} {
			var userID uuid.UUID
			if err := tx.QueryRow(t.Context(), `INSERT INTO users (tenant_id, email, password_hash, status, employee_id)
				VALUES ($1, $2, $3, 'active', $4) RETURNING id`, ten.ID, email, hash, employeeID).Scan(&userID); err != nil {
				return err
			}
			if _, err := tx.Exec(t.Context(), "INSERT INTO user_roles (tenant_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE code = 'employee'",
				ten.ID, userID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	login := func(email string) *browser {
		b := &browser{t: t, h: h, host: ten.Slug + ".localhost:5173", cookies: map[string]*http.Cookie{}}
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": email, "password": password}), http.StatusOK, "")
		return b
	}
	photos := map[string][]byte{"front": facematchtest.Scene(0), "left": facematchtest.Scene(-20), "right": facematchtest.Scene(20)}

	t.Run("unlinked user is told the account is not linked", func(t *testing.T) {
		b := login("ani@wajah.test")
		rec := b.do(http.MethodGet, "/api/v1/me/face-enrollments/status", nil)
		wantStatus(t, rec, http.StatusForbidden, httpapi.ProblemTypeForbidden)
		if !strings.Contains(rec.Body.String(), rbac.NotLinkedDetail) {
			t.Errorf("body = %s", rec.Body)
		}
	})

	t.Run("consent then enrollment", func(t *testing.T) {
		b := login("budi@wajah.test")
		rec := b.do(http.MethodGet, "/api/v1/consent-texts/biometric", nil)
		wantStatus(t, rec, http.StatusOK, "")
		var text httpapi.ConsentText
		if err := json.Unmarshal(rec.Body.Bytes(), &text); err != nil || text.Version == "" {
			t.Fatalf("text = %s", rec.Body)
		}

		ct, body := multipartPhotos(t, photos)
		wantStatus(t, b.doRaw(http.MethodPost, "/api/v1/me/face-enrollments", ct, body), http.StatusConflict, httpapi.ProblemTypeConflict)

		// accepted must be true (contract const).
		wantStatus(t, b.do(http.MethodPost, "/api/v1/me/consents", map[string]any{"kind": "biometric", "text_version": text.Version, "accepted": false}),
			http.StatusUnprocessableEntity, httpapi.ProblemTypeValidation)
		wantStatus(t, b.do(http.MethodPost, "/api/v1/me/consents", map[string]any{"kind": "biometric", "text_version": text.Version, "accepted": true}),
			http.StatusCreated, "")
		wantStatus(t, b.do(http.MethodPost, "/api/v1/me/consents", map[string]any{"kind": "biometric", "text_version": text.Version, "accepted": true}),
			http.StatusOK, "")

		// A missing pose → 422 required on that pose.
		ct, body = multipartPhotos(t, map[string][]byte{"front": photos["front"], "left": photos["left"]})
		rec = b.doRaw(http.MethodPost, "/api/v1/me/face-enrollments", ct, body)
		wantStatus(t, rec, http.StatusUnprocessableEntity, httpapi.ProblemTypeValidation)
		if !strings.Contains(rec.Body.String(), `"field":"right"`) {
			t.Errorf("body = %s", rec.Body)
		}

		// A dark pose → 422 with the assessment of every pose.
		ct, body = multipartPhotos(t, map[string][]byte{"front": photos["front"], "left": facematchtest.Dark(), "right": photos["right"]})
		rec = b.doRaw(http.MethodPost, "/api/v1/me/face-enrollments", ct, body)
		wantStatus(t, rec, http.StatusUnprocessableEntity, httpapi.ProblemTypeValidation)
		var p httpapi.FaceEnrollmentProblem
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Poses == nil || len(*p.Poses) != 3 || (*p.Poses)[1].Accepted {
			t.Fatalf("problem = %s", rec.Body)
		}

		ct, body = multipartPhotos(t, photos)
		rec = b.doRaw(http.MethodPost, "/api/v1/me/face-enrollments", ct, body)
		wantStatus(t, rec, http.StatusCreated, "")
		var res httpapi.FaceEnrollmentResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || !res.Status.Enrolled || len(res.Poses) != 3 {
			t.Fatalf("result = %s", rec.Body)
		}

		rec = b.do(http.MethodGet, "/api/v1/me/face-enrollments/status", nil)
		wantStatus(t, rec, http.StatusOK, "")
		if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), `"enrolled":true`) {
			t.Errorf("status = %v %s", rec.Header(), rec.Body)
		}

		rec = b.do(http.MethodPost, "/api/v1/me/consents/biometric/revoke", nil)
		wantStatus(t, rec, http.StatusOK, "")
		rec = b.do(http.MethodGet, "/api/v1/me/face-enrollments/status", nil)
		if !strings.Contains(rec.Body.String(), `"enrolled":false`) || !strings.Contains(rec.Body.String(), `"consent":null`) {
			t.Errorf("status after revoke = %s", rec.Body)
		}
	})

	t.Run("body above the operation limit is 413", func(t *testing.T) {
		b := login("budi@wajah.test")
		big := bytes.Repeat([]byte{0xFF}, 3<<20)
		ct, body := multipartPhotos(t, map[string][]byte{"front": big, "left": big, "right": big})
		wantStatus(t, b.doRaw(http.MethodPost, "/api/v1/me/face-enrollments", ct, body), http.StatusRequestEntityTooLarge, httpapi.ProblemTypeTooLarge)
	})
}
