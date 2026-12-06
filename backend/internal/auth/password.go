package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// Password length rules (docs/06-modules.md#auth): 12 to 128 characters,
// counted as Unicode code points, no composition rules, not equal to the
// email address.
const (
	PasswordMinLength = 12
	PasswordMaxLength = 128
)

// Argon2Params are the argon2id cost parameters. DefaultArgon2Params follow
// the OWASP minimum for argon2id (19 MiB, 2 passes, 1 lane).
type Argon2Params struct {
	Memory  uint32 // KiB
	Time    uint32
	Threads uint8
	KeyLen  uint32
	SaltLen int
}

var DefaultArgon2Params = Argon2Params{Memory: 19 * 1024, Time: 2, Threads: 1, KeyLen: 32, SaltLen: 16}

var errBadHash = errors.New("auth: malformed password hash")

// HashPassword returns the PHC string of password, e.g.
// $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>.
func HashPassword(password string, p Argon2Params) (string, error) {
	salt := make([]byte, p.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.Memory, p.Time, p.Threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the PHC string encoded.
// The parameters come from encoded, so older hashes keep verifying after
// the defaults change.
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var p Argon2Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return false, errBadHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(len(want))) //nolint:gosec // len of a decoded hash fits in uint32
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

// burnPasswordCheck spends the time of one password verification. Login
// calls it for unknown or unusable accounts, so response time does not
// reveal whether an email is registered.
func burnPasswordCheck(password string) {
	dummyHashOnce.Do(func() {
		dummyHash, _ = HashPassword("hris-dummy-password", DefaultArgon2Params)
	})
	_, _ = VerifyPassword(password, dummyHash)
}

// ValidatePassword checks a new password against the rules and returns one
// field error per broken rule for field.
func ValidatePassword(field, password, email string) []httpapi.FieldError {
	var errs []httpapi.FieldError
	n := utf8.RuneCountInString(password)
	switch {
	case n < PasswordMinLength:
		errs = append(errs, httpapi.FieldError{Field: field, Code: httpapi.FieldCodeTooShort,
			Message: fmt.Sprintf("Password minimal %d karakter.", PasswordMinLength)})
	case n > PasswordMaxLength:
		errs = append(errs, httpapi.FieldError{Field: field, Code: httpapi.FieldCodeTooLong,
			Message: fmt.Sprintf("Password maksimal %d karakter.", PasswordMaxLength)})
	}
	if strings.EqualFold(strings.TrimSpace(password), strings.TrimSpace(email)) {
		errs = append(errs, httpapi.FieldError{Field: field, Code: FieldCodeSameAsEmail,
			Message: "Password tidak boleh sama dengan email."})
	}
	return errs
}
