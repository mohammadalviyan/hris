package fieldcrypt

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt/fieldcryptdb"
)

// Wrapper wraps and unwraps tenant root keys with a master key. Production
// uses a KMS in an Indonesian region; development uses LocalWrapper.
type Wrapper interface {
	// KeyID names the master key; it is stored with every wrapped key.
	KeyID() string
	Wrap(ctx context.Context, key, aad []byte) ([]byte, error)
	Unwrap(ctx context.Context, wrapped, aad []byte) ([]byte, error)
}

// LocalWrapper wraps keys with AES-256-GCM under a master key held in
// process memory. Use it only in development and tests.
type LocalWrapper struct {
	id   string
	aead cipher.AEAD
}

// NewLocalWrapper returns a wrapper for a 32-byte master key. id names the
// key in tenant_keys.master_key_id, e.g. "local:v1".
func NewLocalWrapper(id string, masterKey []byte) (*LocalWrapper, error) {
	if len(masterKey) != KeySize {
		return nil, fmt.Errorf("fieldcrypt: master key has %d bytes, want %d", len(masterKey), KeySize)
	}
	aead, err := newGCM(masterKey)
	if err != nil {
		return nil, err
	}
	return &LocalWrapper{id: id, aead: aead}, nil
}

// ParseMasterKey decodes a base64 master key, as stored in
// FIELD_ENCRYPTION_MASTER_KEY. Generate one with `openssl rand -base64 32`.
func ParseMasterKey(s string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		// The decode error can echo part of the key, so it is not wrapped.
		return nil, errors.New("fieldcrypt: master key is not valid base64")
	}
	if len(key) != KeySize {
		return nil, fmt.Errorf("fieldcrypt: master key has %d bytes, want %d", len(key), KeySize)
	}
	return key, nil
}

func (w *LocalWrapper) KeyID() string { return w.id }

func (w *LocalWrapper) Wrap(_ context.Context, key, aad []byte) ([]byte, error) {
	nonce := make([]byte, nonceSize, nonceSize+len(key)+w.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("fieldcrypt: nonce: %w", err)
	}
	return w.aead.Seal(nonce, nonce, key, aad), nil
}

func (w *LocalWrapper) Unwrap(_ context.Context, wrapped, aad []byte) ([]byte, error) {
	if len(wrapped) < nonceSize {
		return nil, ErrDecrypt
	}
	key, err := w.aead.Open(nil, wrapped[:nonceSize], wrapped[nonceSize:], aad)
	if err != nil {
		return nil, fmt.Errorf("fieldcrypt: unwrap tenant key: %w", ErrDecrypt)
	}
	return key, nil
}

// Keyring loads tenant keys from tenant_keys, unwraps them with the master
// key and caches the resulting ciphers per tenant. It is safe for
// concurrent use; create one per process.
type Keyring struct {
	wrapper Wrapper

	mu    sync.Mutex
	cache map[uuid.UUID]*TenantCipher
}

// NewKeyring returns a keyring that unwraps with w.
func NewKeyring(w Wrapper) *Keyring {
	return &Keyring{wrapper: w, cache: make(map[uuid.UUID]*TenantCipher)}
}

// ForTenant returns the cipher of tenantID. db must run inside that
// tenant's transaction (platform.InTenantTx): tenant_keys is protected by
// RLS like every tenant table. After the first call the cipher comes from
// the cache without a query.
func (k *Keyring) ForTenant(ctx context.Context, db fieldcryptdb.DBTX, tenantID uuid.UUID) (*TenantCipher, error) {
	k.mu.Lock()
	c, ok := k.cache[tenantID]
	k.mu.Unlock()
	if ok {
		return c, nil
	}

	c, err := k.load(ctx, db, tenantID)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.cache[tenantID] = c
	k.mu.Unlock()
	return c, nil
}

// Forget drops the cached cipher of tenantID, so the next ForTenant reads
// tenant_keys again (after a key version is added).
func (k *Keyring) Forget(tenantID uuid.UUID) {
	k.mu.Lock()
	delete(k.cache, tenantID)
	k.mu.Unlock()
}

func (k *Keyring) load(ctx context.Context, db fieldcryptdb.DBTX, tenantID uuid.UUID) (*TenantCipher, error) {
	rows, err := fieldcryptdb.New(db).ListTenantKeys(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("fieldcrypt: list tenant keys: %w", err)
	}
	roots := make(map[uint32][]byte, len(rows))
	for _, r := range rows {
		version, err := keyVersion(r.Version)
		if err != nil {
			return nil, err
		}
		root, err := k.wrapper.Unwrap(ctx, r.WrappedKey, wrapAAD(tenantID, version))
		if err != nil {
			return nil, fmt.Errorf("fieldcrypt: key version %d (master key %s): %w", version, r.MasterKeyID, err)
		}
		roots[version] = root
	}
	return newTenantCipher(tenantID, roots)
}

// CreateTenantKey generates the next root key version of tenantID, wraps it
// and inserts it into tenant_keys. db must run inside that tenant's
// transaction as a role allowed to write tenant_keys (hris_owner through
// hrisctl; hris_app may only read).
func (k *Keyring) CreateTenantKey(ctx context.Context, db fieldcryptdb.DBTX, tenantID uuid.UUID) (uint32, error) {
	q := fieldcryptdb.New(db)
	rows, err := q.ListTenantKeys(ctx, tenantID)
	if err != nil {
		return 0, fmt.Errorf("fieldcrypt: list tenant keys: %w", err)
	}
	var version uint32 = 1
	if n := len(rows); n > 0 {
		last, err := keyVersion(rows[n-1].Version)
		if err != nil {
			return 0, err
		}
		version = last + 1
	}

	root := make([]byte, KeySize)
	if _, err := rand.Read(root); err != nil {
		return 0, fmt.Errorf("fieldcrypt: generate key: %w", err)
	}
	wrapped, err := k.wrapper.Wrap(ctx, root, wrapAAD(tenantID, version))
	if err != nil {
		return 0, fmt.Errorf("fieldcrypt: wrap tenant key: %w", err)
	}
	if err := q.InsertTenantKey(ctx, fieldcryptdb.InsertTenantKeyParams{
		TenantID:    tenantID,
		Version:     int32(version), //nolint:gosec // version comes from an int32 column plus one; checked by keyVersion
		WrappedKey:  wrapped,
		MasterKeyID: k.wrapper.KeyID(),
	}); err != nil {
		return 0, fmt.Errorf("fieldcrypt: insert tenant key: %w", err)
	}
	k.Forget(tenantID)
	return version, nil
}

// wrapAAD binds a wrapped key to its tenant and version, so a wrapped key
// copied to another tenant's row does not unwrap.
func wrapAAD(tenantID uuid.UUID, version uint32) []byte {
	return []byte("hris/tenant-key/" + tenantID.String() + "/" + strconv.FormatUint(uint64(version), 10))
}

func keyVersion(v int32) (uint32, error) {
	if v <= 0 || v == 1<<31-1 {
		return 0, fmt.Errorf("fieldcrypt: invalid key version %d", v)
	}
	return uint32(v), nil
}
