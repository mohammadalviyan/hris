package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// newSecretToken returns a random 256-bit URL-safe token (43 characters)
// and its SHA-256. Session cookies and one-time links carry the token; the
// database keeps only the hash.
func newSecretToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("auth: token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

// hashToken is the stored form of a session or link token.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Recovery codes: RecoveryCodeCount per user, each 80 random bits written
// as 16 lower-case base32 characters in groups of four
// (k7m2-q9xw-4dpa-8hfn). 80 bits make a salted SHA-256 enough; argon2 is
// not needed for codes that are not chosen by people.
const (
	RecoveryCodeCount = 10
	recoveryCodeBytes = 10
)

var recoveryEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func newRecoveryCodes() ([]string, error) {
	codes := make([]string, RecoveryCodeCount)
	for i := range codes {
		b := make([]byte, recoveryCodeBytes)
		if _, err := rand.Read(b); err != nil {
			return nil, fmt.Errorf("auth: recovery code: %w", err)
		}
		s := strings.ToLower(recoveryEncoding.EncodeToString(b))
		codes[i] = s[0:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16]
	}
	return codes, nil
}

// normalizeRecoveryCode drops hyphens and spaces and lower-cases, so codes
// typed with other separators or capitals still match.
func normalizeRecoveryCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(code) {
		if r == '-' || r == ' ' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// hashRecoveryCode binds the code to its user, so equal codes of two users
// hash differently.
func hashRecoveryCode(userID uuid.UUID, code string) []byte {
	h := sha256.New()
	h.Write([]byte("hris recovery code v1\x00"))
	h.Write(userID[:])
	h.Write([]byte(normalizeRecoveryCode(code)))
	return h.Sum(nil)
}
