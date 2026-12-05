// Package fieldcrypt encrypts sensitive columns (NIK, NPWP, bank accounts,
// TOTP secrets, salaries, payroll amounts, face embeddings) with envelope
// encryption.
//
// Each tenant has a random 256-bit root key per version, stored in
// tenant_keys wrapped by a master key (Wrapper: KMS in production,
// LocalWrapper in development). From a root key, HKDF derives:
//
//   - an AES-256-GCM key that seals field values (Seal, Open), and
//   - an HMAC-SHA256 key for blind indexes (BlindIndex), so an encrypted
//     column that must be unique or looked up by equality gets a companion
//     *_bidx column with a unique index.
//
// Ciphertext layout: format byte 0x01, key version (uint32 big endian),
// 12-byte nonce, then the GCM ciphertext and tag. The tenant id and the
// field name are bound as additional data, so a value copied to another
// tenant or another column fails to open.
//
// Unwrapped keys are cached per tenant by Keyring; after the first lookup,
// Seal and Open are pure CPU work (AES-GCM), cheap enough to decrypt a
// 2,000-employee payroll run in the worker.
package fieldcrypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

const (
	// KeySize is the size of root keys and of the local master key.
	KeySize = 32

	formatV1   byte = 0x01
	nonceSize       = 12
	headerSize      = 1 + 4 + nonceSize

	infoSeal       = "hris/fieldcrypt/seal/v1"
	infoBlindIndex = "hris/fieldcrypt/blind-index/v1"
)

// Errors callers may branch on.
var (
	// ErrDecrypt means the ciphertext is malformed, was sealed for another
	// tenant or field, or was tampered with.
	ErrDecrypt = errors.New("fieldcrypt: cannot decrypt value")
	// ErrUnknownKeyVersion means the ciphertext names a key version the
	// tenant does not have.
	ErrUnknownKeyVersion = errors.New("fieldcrypt: unknown key version")
	// ErrNoTenantKey means the tenant has no row in tenant_keys yet.
	ErrNoTenantKey = errors.New("fieldcrypt: tenant has no data key")
)

// TenantCipher seals and opens field values of one tenant. It is safe for
// concurrent use.
type TenantCipher struct {
	tenantID uuid.UUID
	current  uint32
	aeads    map[uint32]cipher.AEAD
	bidxKey  []byte
}

// newTenantCipher builds a cipher from unwrapped root keys by version. The
// highest version seals new values; blind indexes always use the lowest
// version, so they stay stable when a new key version is added (rotating
// the blind index key means recomputing every *_bidx column).
func newTenantCipher(tenantID uuid.UUID, rootKeys map[uint32][]byte) (*TenantCipher, error) {
	if len(rootKeys) == 0 {
		return nil, ErrNoTenantKey
	}
	c := &TenantCipher{tenantID: tenantID, aeads: make(map[uint32]cipher.AEAD, len(rootKeys))}
	var lowest uint32
	for version, root := range rootKeys {
		if len(root) != KeySize {
			return nil, fmt.Errorf("fieldcrypt: key version %d has %d bytes, want %d", version, len(root), KeySize)
		}
		sealKey, err := hkdf.Key(sha256.New, root, nil, infoSeal, KeySize)
		if err != nil {
			return nil, fmt.Errorf("fieldcrypt: derive seal key: %w", err)
		}
		aead, err := newGCM(sealKey)
		if err != nil {
			return nil, err
		}
		c.aeads[version] = aead
		if version > c.current {
			c.current = version
		}
		if lowest == 0 || version < lowest {
			lowest = version
		}
	}
	bidxKey, err := hkdf.Key(sha256.New, rootKeys[lowest], nil, infoBlindIndex, KeySize)
	if err != nil {
		return nil, fmt.Errorf("fieldcrypt: derive blind index key: %w", err)
	}
	c.bidxKey = bidxKey
	return c, nil
}

// Seal encrypts plaintext for field, a stable column name such as
// "entities.npwp". A nil plaintext stays nil so nullable columns stay NULL.
func (c *TenantCipher) Seal(field string, plaintext []byte) ([]byte, error) {
	if plaintext == nil {
		return nil, nil
	}
	out := make([]byte, headerSize, headerSize+len(plaintext)+c.aeads[c.current].Overhead())
	out[0] = formatV1
	binary.BigEndian.PutUint32(out[1:5], c.current)
	nonce := out[5:headerSize]
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("fieldcrypt: nonce: %w", err)
	}
	return c.aeads[c.current].Seal(out, nonce, plaintext, c.aad(field)), nil
}

// Open decrypts a value sealed by Seal for the same tenant and field. A nil
// ciphertext opens to nil.
func (c *TenantCipher) Open(field string, ciphertext []byte) ([]byte, error) {
	if ciphertext == nil {
		return nil, nil
	}
	if len(ciphertext) < headerSize || ciphertext[0] != formatV1 {
		return nil, ErrDecrypt
	}
	version := binary.BigEndian.Uint32(ciphertext[1:5])
	aead, ok := c.aeads[version]
	if !ok {
		return nil, fmt.Errorf("%w: %d", ErrUnknownKeyVersion, version)
	}
	plaintext, err := aead.Open(nil, ciphertext[5:headerSize], ciphertext[headerSize:], c.aad(field))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}

// SealString and OpenString are Seal and Open for text columns.
func (c *TenantCipher) SealString(field, plaintext string) ([]byte, error) {
	return c.Seal(field, []byte(plaintext))
}

func (c *TenantCipher) OpenString(field string, ciphertext []byte) (string, error) {
	b, err := c.Open(field, ciphertext)
	return string(b), err
}

// BlindIndex returns a deterministic keyed hash of value for field. Equal
// values give equal indexes within one tenant and field, so a unique index
// on (tenant_id, <col>_bidx) enforces uniqueness and WHERE <col>_bidx = $1
// finds a row without decrypting. Normalize value first (trim, strip
// separators) so equal values hash equally.
func (c *TenantCipher) BlindIndex(field string, value []byte) []byte {
	mac := hmac.New(sha256.New, c.bidxKey)
	mac.Write(c.aad(field))
	mac.Write([]byte{0})
	mac.Write(value)
	return mac.Sum(nil)
}

// KeyVersion returns the key version new values are sealed with.
func (c *TenantCipher) KeyVersion() uint32 { return c.current }

func (c *TenantCipher) aad(field string) []byte {
	aad := make([]byte, 0, 16+1+len(field))
	aad = append(aad, c.tenantID[:]...)
	aad = append(aad, 0)
	return append(aad, field...)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("fieldcrypt: aes: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("fieldcrypt: gcm: %w", err)
	}
	return aead, nil
}
