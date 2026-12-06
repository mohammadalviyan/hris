package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// fixtureSpec is a small OpenAPI 3.1 document with one operation that has
// a body and query parameters, so validation can be tested before the real
// contract has such an endpoint.
const fixtureSpec = `
openapi: 3.1.0
info: {title: fixture, version: "1"}
servers: [{url: /}]
paths:
  /api/v1/employees:
    post:
      operationId: createEmployee
      parameters:
        - name: limit
          in: query
          schema: {type: integer, minimum: 1, maximum: 100}
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              required: [name, email, base_salary]
              additionalProperties: false
              properties:
                name: {type: string, minLength: 2, maxLength: 5}
                email: {type: string, format: email}
                base_salary: {type: integer, format: int64, minimum: 0}
                contract_type: {type: string, enum: [pkwt, pkwtt]}
                note: {type: [string, "null"], maxLength: 3}
                children:
                  type: array
                  maxItems: 2
                  items:
                    type: object
                    required: [name]
                    properties:
                      name: {type: string, minLength: 1}
      responses:
        '204': {description: ok}
  /api/v1/profile:
    patch:
      operationId: updateProfile
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              minProperties: 1
              additionalProperties: false
              properties:
                name: {type: string}
      responses:
        '204': {description: ok}
`

func newFixtureValidator(t *testing.T) http.Handler {
	t.Helper()
	loader := openapi3.NewLoader()
	spec, err := loader.LoadFromData([]byte(fixtureSpec))
	if err != nil {
		t.Fatalf("load fixture spec: %v", err)
	}
	if err := spec.Validate(loader.Context); err != nil {
		t.Fatalf("validate fixture spec: %v", err)
	}
	ew := httpapi.NewErrorWriter(discardLogger())
	validate, err := httpapi.NewRequestValidator(spec, ew)
	if err != nil {
		t.Fatalf("NewRequestValidator: %v", err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The body must still be readable after validation.
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Body", string(body))
		w.WriteHeader(http.StatusNoContent)
	})
	return httpapi.RequestID(validate(next))
}

func TestRequestValidator(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		target      string
		contentType string
		body        string
		wantStatus  int
		wantType    string
		wantFields  map[string]string // field -> code
	}{
		{
			name:       "valid request passes through",
			method:     http.MethodPost,
			target:     "/api/v1/employees?limit=10",
			body:       `{"name":"Sri","email":"sri@nusantara.test","base_salary":12500000,"note":null}`,
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "missing required fields are each reported",
			method:     http.MethodPost,
			target:     "/api/v1/employees",
			body:       `{"name":"Sri"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantType:   httpapi.ProblemTypeValidation,
			wantFields: map[string]string{"email": "required", "base_salary": "required"},
		},
		{
			name:   "every invalid field is reported at once",
			method: http.MethodPost,
			target: "/api/v1/employees?limit=500",
			body: `{"name":"Sriwijaya","email":"bukan-email","base_salary":-1,"contract_type":"magang",` +
				`"note":"panjang","children":[{"name":"A"},{}],"nik":"3174"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantType:   httpapi.ProblemTypeValidation,
			wantFields: map[string]string{
				"limit":           "too_large",
				"name":            "too_long",
				"email":           "invalid_format",
				"base_salary":     "too_small",
				"contract_type":   "invalid_enum",
				"note":            "too_long",
				"children.1.name": "required",
				"nik":             "unknown_field",
			},
		},
		{
			name:       "wrong types",
			method:     http.MethodPost,
			target:     "/api/v1/employees?limit=abc",
			body:       `{"name":"Sri","email":"sri@nusantara.test","base_salary":"12500000"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantType:   httpapi.ProblemTypeValidation,
			wantFields: map[string]string{"limit": "invalid_type", "base_salary": "invalid_type"},
		},
		{
			name:       "malformed JSON is a bad request",
			method:     http.MethodPost,
			target:     "/api/v1/employees",
			body:       `{"name":`,
			wantStatus: http.StatusBadRequest,
			wantType:   httpapi.ProblemTypeBadRequest,
		},
		{
			name:       "missing body is a bad request",
			method:     http.MethodPost,
			target:     "/api/v1/employees",
			wantStatus: http.StatusBadRequest,
			wantType:   httpapi.ProblemTypeBadRequest,
		},
		{
			name:        "undeclared content type is a bad request",
			method:      http.MethodPost,
			target:      "/api/v1/employees",
			contentType: "text/plain",
			body:        `hello`,
			wantStatus:  http.StatusBadRequest,
			wantType:    httpapi.ProblemTypeBadRequest,
		},
		{
			name:       "oversized body is rejected",
			method:     http.MethodPost,
			target:     "/api/v1/employees",
			body:       `{"name":"` + strings.Repeat("a", httpapi.MaxRequestBodyBytes) + `"}`,
			wantStatus: http.StatusRequestEntityTooLarge,
			wantType:   httpapi.ProblemTypeTooLarge,
		},
		{
			name:       "unknown path passes through to the router",
			method:     http.MethodGet,
			target:     "/api/v1/nope",
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "unknown method passes through to the router",
			method:     http.MethodDelete,
			target:     "/api/v1/employees",
			wantStatus: http.StatusNoContent,
		},
	}

	h := newFixtureValidator(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body io.Reader
			if tc.body != "" {
				body = strings.NewReader(tc.body)
			}
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.target, body)
			ct := tc.contentType
			if ct == "" && tc.body != "" {
				ct = "application/json"
			}
			if ct != "" {
				req.Header.Set("Content-Type", ct)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.wantStatus, rec.Body)
			}
			if tc.wantStatus == http.StatusNoContent {
				if tc.body != "" && rec.Header().Get("X-Body") != tc.body {
					t.Errorf("handler read body %q, want %q", rec.Header().Get("X-Body"), tc.body)
				}
				return
			}

			p := decodeProblem(t, rec)
			if p.Type != tc.wantType {
				t.Errorf("type = %q, want %q", p.Type, tc.wantType)
			}
			if tc.wantFields == nil {
				return
			}
			got := map[string]string{}
			if p.Errors != nil {
				for _, fe := range *p.Errors {
					got[fe.Field] = fe.Code
					if fe.Message == "" {
						t.Errorf("field %q has no message", fe.Field)
					}
				}
			}
			if len(got) != len(tc.wantFields) {
				t.Errorf("fields = %v, want %v", got, tc.wantFields)
			}
			for field, code := range tc.wantFields {
				if got[field] != code {
					t.Errorf("field %q code = %q, want %q (all: %v)", field, got[field], code, got)
				}
			}
		})
	}
}

func TestRequestValidatorMessages(t *testing.T) {
	h := newFixtureValidator(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/employees",
		strings.NewReader(`{"name":"Sriwijaya","base_salary":-1}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	p := decodeProblem(t, rec)
	want := map[string]string{
		"name":        "Maksimal 5 karakter.",
		"email":       "Wajib diisi.",
		"base_salary": "Minimal 0.",
	}
	if p.Errors == nil {
		t.Fatalf("no field errors in %+v", p)
	}
	for _, fe := range *p.Errors {
		if w, ok := want[fe.Field]; ok && fe.Message != w {
			t.Errorf("field %q message = %q, want %q", fe.Field, fe.Message, w)
		}
	}
}

func TestRequestValidatorEmptyPatch(t *testing.T) {
	h := newFixtureValidator(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/v1/profile", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body %s", rec.Code, rec.Body)
	}
	p := decodeProblem(t, rec)
	if p.Errors == nil || len(*p.Errors) != 1 {
		t.Fatalf("field errors = %+v", p.Errors)
	}
	fe := (*p.Errors)[0]
	if fe.Code != httpapi.FieldCodeTooShort || fe.Message != "Kirim minimal satu perubahan." {
		t.Errorf("field error = %+v", fe)
	}
}
