package auth

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// fastArgon2 keeps tests quick; production uses DefaultArgon2Params.
var fastArgon2 = Argon2Params{Memory: 1024, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("kata sandi panjang", DefaultArgon2Params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash = %q, want an argon2id PHC string", hash)
	}
	if ok, err := VerifyPassword("kata sandi panjang", hash); err != nil || !ok {
		t.Errorf("verify correct password = %v, %v", ok, err)
	}
	if ok, err := VerifyPassword("kata sandi lain!!", hash); err != nil || ok {
		t.Errorf("verify wrong password = %v, %v", ok, err)
	}
	other, _ := HashPassword("kata sandi panjang", DefaultArgon2Params)
	if other == hash {
		t.Error("two hashes of one password are equal: salt missing")
	}
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$AA$AA", "$argon2id$v=19$m=x$AA$AA"} {
		if _, err := VerifyPassword("x", bad); err == nil {
			t.Errorf("VerifyPassword(%q) accepted a malformed hash", bad)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		password  string
		wantCodes []string
	}{
		{"123456789012", nil},
		{"12345678901", []string{httpapi.FieldCodeTooShort}},
		{strings.Repeat("a", 128), nil},
		{strings.Repeat("a", 129), []string{httpapi.FieldCodeTooLong}},
		// Twelve code points, more bytes.
		{"ééééééééééé", []string{httpapi.FieldCodeTooShort}},
		{"éééééééééééé", nil},
		{"Admin@Nusantara.test", []string{FieldCodeSameAsEmail}},
	}
	for _, tc := range tests {
		errs := ValidatePassword("password", tc.password, "admin@nusantara.test")
		var codes []string
		for _, e := range errs {
			codes = append(codes, e.Code)
			if e.Field != "password" || e.Message == "" {
				t.Errorf("field error %+v lacks field or message", e)
			}
		}
		if !slices.Equal(codes, tc.wantCodes) {
			t.Errorf("ValidatePassword(%q) codes = %v, want %v", tc.password, codes, tc.wantCodes)
		}
	}
}

// RFC 6238 appendix B, SHA1, truncated to 6 digits.
func TestTOTPCodeMatchesRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	vectors := map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037"}
	for unix, want := range vectors {
		if got := totpCode(secret, totpStep(time.Unix(unix, 0))); got != want {
			t.Errorf("code at %d = %s, want %s", unix, got, want)
		}
	}
}

func TestVerifyTOTP(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111109, 0)
	step := totpStep(now)

	if got, ok := verifyTOTP(secret, totpCode(secret, step), now, nil); !ok || got != step {
		t.Errorf("current code: step %d ok %v", got, ok)
	}
	if _, ok := verifyTOTP(secret, totpCode(secret, step-1), now, nil); !ok {
		t.Error("previous step refused; one step of clock skew must pass")
	}
	if _, ok := verifyTOTP(secret, totpCode(secret, step+1), now, nil); !ok {
		t.Error("next step refused; one step of clock skew must pass")
	}
	if _, ok := verifyTOTP(secret, totpCode(secret, step-2), now, nil); ok {
		t.Error("code two steps old accepted")
	}
	last := step
	if _, ok := verifyTOTP(secret, totpCode(secret, step), now, &last); ok {
		t.Error("replayed code accepted")
	}
	if _, ok := verifyTOTP(secret, "12345", now, nil); ok {
		t.Error("short code accepted")
	}
}

func TestOTPAuthURIAndQR(t *testing.T) {
	uri := otpauthURI([]byte("12345678901234567890"), "HRIS PT Nusantara", "admin@nusantara.test")
	for _, want := range []string{"otpauth://totp/HRIS%20PT%20Nusantara:admin@nusantara.test?", "secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", "issuer=HRIS+PT+Nusantara", "digits=6", "period=30"} {
		if !strings.Contains(uri, want) {
			t.Errorf("uri %q lacks %q", uri, want)
		}
	}
	qr, err := qrDataURI(uri)
	if err != nil || !strings.HasPrefix(qr, "data:image/png;base64,iVBOR") {
		t.Errorf("qr = %.40q, %v; want a PNG data URI", qr, err)
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, err := newRecoveryCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != RecoveryCodeCount {
		t.Fatalf("got %d codes", len(codes))
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 19 || strings.Count(c, "-") != 3 || c != strings.ToLower(c) {
			t.Errorf("code %q is not xxxx-xxxx-xxxx-xxxx", c)
		}
		if seen[c] {
			t.Errorf("duplicate code %q", c)
		}
		seen[c] = true
	}
	user, other := uuid.New(), uuid.New()
	c := codes[0]
	typed := strings.ToUpper(strings.ReplaceAll(c, "-", " "))
	if string(hashRecoveryCode(user, c)) != string(hashRecoveryCode(user, typed)) {
		t.Error("code typed with spaces and capitals does not match")
	}
	if string(hashRecoveryCode(user, c)) == string(hashRecoveryCode(other, c)) {
		t.Error("recovery code hash is not bound to the user")
	}
}

func TestBuildMenu(t *testing.T) {
	codes := func(items []httpapi.MenuItem, group httpapi.MenuItemGroup) []string {
		var out []string
		for _, it := range items {
			if it.Group == group {
				out = append(out, string(it.Code))
			}
		}
		return out
	}
	tests := []struct {
		name        string
		roles       []string
		manager     bool
		hasEmployee bool
		wantMe      []string
		wantWork    []string
	}{
		{"first super admin without employee", []string{RoleSuperAdmin}, false, false, nil,
			[]string{"hr_dashboard", "employees", "organization", "attendance_recap", "approvals", "payroll", "reports", "settings", "audit_log"}},
		{"hr admin", []string{RoleHRAdmin, RoleEmployee}, false, true,
			[]string{"home", "clock_in", "my_attendance", "my_leave", "my_payslips", "my_profile"},
			[]string{"hr_dashboard", "employees", "organization", "attendance_recap", "approvals", "reports", "settings"}},
		{"payroll admin has no approvals or audit log", []string{RolePayrollAdmin}, false, true,
			[]string{"home", "clock_in", "my_attendance", "my_leave", "my_payslips", "my_profile"},
			[]string{"hr_dashboard", "employees", "organization", "attendance_recap", "payroll", "reports", "settings"}},
		{"employee", []string{RoleEmployee}, false, true,
			[]string{"home", "clock_in", "my_attendance", "my_leave", "my_payslips", "my_profile"},
			[]string{"organization"}},
		{"employee who manages a team", []string{RoleEmployee}, true, true,
			[]string{"home", "clock_in", "my_attendance", "my_leave", "my_payslips", "my_profile"},
			[]string{"employees", "organization", "attendance_recap", "approvals", "reports"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			items := buildMenu(tc.roles, tc.manager, tc.hasEmployee)
			if got := codes(items, httpapi.MenuItemGroupMe); !slices.Equal(got, tc.wantMe) {
				t.Errorf("me = %v, want %v", got, tc.wantMe)
			}
			if got := codes(items, httpapi.MenuItemGroupWork); !slices.Equal(got, tc.wantWork) {
				t.Errorf("work = %v, want %v", got, tc.wantWork)
			}
		})
	}
}

func TestRequiresMFA(t *testing.T) {
	for _, r := range []string{RoleSuperAdmin, RoleHRAdmin, RolePayrollAdmin} {
		if !requiresMFA([]string{RoleEmployee, r}) {
			t.Errorf("%s does not require 2FA", r)
		}
	}
	if requiresMFA([]string{RoleEmployee}) || requiresMFA(nil) {
		t.Error("employee requires 2FA")
	}
}
