package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP uses HMAC-SHA1; every authenticator app supports it.
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"

	"rsc.io/qr"
)

// TOTP parameters (RFC 6238 defaults, understood by all authenticator apps).
const (
	totpPeriod     = 30 * time.Second
	totpDigits     = 6
	totpSecretSize = 20 // 160 bits, as RFC 4226 recommends
	// totpSkew accepts the previous and the next time step, for clocks that
	// drift up to 30 seconds.
	totpSkew = 1
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// newTOTPSecret returns a random secret.
func newTOTPSecret() ([]byte, error) {
	b := make([]byte, totpSecretSize)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("auth: totp secret: %w", err)
	}
	return b, nil
}

// totpStep returns the time step of t.
func totpStep(t time.Time) int64 {
	return t.Unix() / int64(totpPeriod/time.Second)
}

// totpCode returns the code of secret for step (RFC 4226 HOTP).
func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) //nolint:gosec // steps are positive
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, v%1_000_000)
}

// verifyTOTP checks code against the steps around now. A step at or before
// lastStep was already used and is refused, so a code cannot be replayed.
// It returns the matched step.
func verifyTOTP(secret []byte, code string, now time.Time, lastStep *int64) (int64, bool) {
	if len(code) != totpDigits {
		return 0, false
	}
	current := totpStep(now)
	matched, ok := int64(0), false
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		step := current + d
		if step < 0 || (lastStep != nil && step <= *lastStep) {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, step)), []byte(code)) == 1 && !ok {
			matched, ok = step, true
		}
	}
	return matched, ok
}

// otpauthURI is the key URI authenticator apps read from the QR code.
func otpauthURI(secret []byte, issuer, account string) string {
	q := url.Values{}
	q.Set("secret", totpEncoding.EncodeToString(secret))
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(totpDigits))
	q.Set("period", fmt.Sprint(int(totpPeriod/time.Second)))
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// qrDataURI renders text as a QR code PNG data URI.
func qrDataURI(text string) (string, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", fmt.Errorf("auth: qr: %w", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()), nil
}
