package fieldcrypt_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

func newKeyring(t *testing.T) *fieldcrypt.Keyring {
	t.Helper()
	master := make([]byte, fieldcrypt.KeySize)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	w, err := fieldcrypt.NewLocalWrapper("local:test", master)
	if err != nil {
		t.Fatal(err)
	}
	return fieldcrypt.NewKeyring(w)
}

// tenantWithKey creates a tenant and its first data key through the owner,
// as hrisctl does.
func tenantWithKey(t *testing.T, owner *pgxpool.Pool, keys *fieldcrypt.Keyring) platform.TenantSession {
	t.Helper()
	id, _ := dbtest.NewTenant(t, owner)
	s := platform.TenantSession{TenantID: id}
	if err := platform.InTenantTx(t.Context(), owner, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := keys.CreateTenantKey(t.Context(), tx, id)
		return err
	}); err != nil {
		t.Fatalf("create tenant key: %v", err)
	}
	return s
}

// TestEncryptedFieldsAreNotPlaintext is the HRIS-003 invariant: values
// written through fieldcrypt are stored as ciphertext, and the app role
// reads them back only by decrypting.
func TestEncryptedFieldsAreNotPlaintext(t *testing.T) {
	app, owner := dbtest.Open(t)
	keys := newKeyring(t)
	s := tenantWithKey(t, owner, keys)
	ctx := t.Context()

	const npwp = "0123456789012345"
	const totp = "JBSWY3DPEHPK3PXP"
	var entityID, userID uuid.UUID

	err := platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		c, err := keys.ForTenant(ctx, tx, s.TenantID)
		if err != nil {
			return err
		}
		npwpCT, err := c.SealString("entities.npwp", npwp)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			"INSERT INTO entities (tenant_id, legal_name, npwp, npwp_bidx) VALUES ($1, 'PT Uji', $2, $3) RETURNING id",
			s.TenantID, npwpCT, c.BlindIndex("entities.npwp", []byte(npwp)),
		).Scan(&entityID); err != nil {
			return err
		}
		totpCT, err := c.SealString("users.totp_secret", totp)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			"INSERT INTO users (tenant_id, email, totp_secret) VALUES ($1, $2, $3) RETURNING id",
			s.TenantID, "enc-"+uuid.NewString()+"@uji.test", totpCT,
		).Scan(&userID)
	})
	if err != nil {
		t.Fatalf("insert encrypted rows: %v", err)
	}

	// The raw column bytes, read as the owner, contain neither value.
	var rawNPWP, rawBidx, rawTOTP []byte
	if err := platform.InTenantTx(ctx, owner, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT npwp, npwp_bidx FROM entities WHERE id = $1", entityID).Scan(&rawNPWP, &rawBidx); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT totp_secret FROM users WHERE id = $1", userID).Scan(&rawTOTP)
	}); err != nil {
		t.Fatalf("read raw: %v", err)
	}
	for name, raw := range map[string][]byte{"entities.npwp": rawNPWP, "entities.npwp_bidx": rawBidx, "users.totp_secret": rawTOTP} {
		if len(raw) == 0 || bytes.Contains(raw, []byte(npwp)) || bytes.Contains(raw, []byte(totp)) {
			t.Errorf("%s stored as %q: empty or contains plaintext", name, raw)
		}
	}

	// The app decrypts with the tenant key; the blind index finds the row
	// and rejects a second entity with the same NPWP.
	err = platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		c, err := keys.ForTenant(ctx, tx, s.TenantID)
		if err != nil {
			return err
		}
		var ct []byte
		if err := tx.QueryRow(ctx, "SELECT npwp FROM entities WHERE npwp_bidx = $1",
			c.BlindIndex("entities.npwp", []byte(npwp))).Scan(&ct); err != nil {
			return err
		}
		got, err := c.OpenString("entities.npwp", ct)
		if err != nil || got != npwp {
			t.Errorf("OpenString() = %q, %v; want %q", got, err, npwp)
		}
		dup, _ := c.SealString("entities.npwp", npwp)
		_, err = tx.Exec(ctx, "INSERT INTO entities (tenant_id, legal_name, npwp, npwp_bidx) VALUES ($1, 'PT Kembar', $2, $3)",
			s.TenantID, dup, c.BlindIndex("entities.npwp", []byte(npwp)))
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Errorf("duplicate NPWP insert error = %v, want unique violation 23505", err)
	}
}

// TestKeyringIsolation checks a tenant session cannot load another
// tenant's key, and a key of tenant A cannot open tenant B's values.
func TestKeyringIsolation(t *testing.T) {
	app, owner := dbtest.Open(t)
	keys := newKeyring(t)
	a := tenantWithKey(t, owner, keys)
	b := tenantWithKey(t, owner, keys)
	ctx := t.Context()

	err := platform.InTenantTx(ctx, app, a, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := newKeyring(t).ForTenant(ctx, tx, b.TenantID)
		if !errors.Is(err, fieldcrypt.ErrNoTenantKey) {
			t.Errorf("ForTenant(B) in A's session error = %v, want ErrNoTenantKey (RLS hides B's key)", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var ctB []byte
	if err := platform.InTenantTx(ctx, app, b, pgx.TxOptions{}, func(tx pgx.Tx) error {
		c, err := keys.ForTenant(ctx, tx, b.TenantID)
		if err != nil {
			return err
		}
		ctB, err = c.Seal("f", []byte("rahasia"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := platform.InTenantTx(ctx, app, a, pgx.TxOptions{}, func(tx pgx.Tx) error {
		c, err := keys.ForTenant(ctx, tx, a.TenantID)
		if err != nil {
			return err
		}
		if _, err := c.Open("f", ctB); !errors.Is(err, fieldcrypt.ErrDecrypt) {
			t.Errorf("A opens B's value: error = %v, want ErrDecrypt", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestKeyringRotation adds a key version: old values still open, new ones
// use the new version.
func TestKeyringRotation(t *testing.T) {
	app, owner := dbtest.Open(t)
	keys := newKeyring(t)
	s := tenantWithKey(t, owner, keys)
	ctx := t.Context()

	var old []byte
	_ = platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		c, err := keys.ForTenant(ctx, tx, s.TenantID)
		if err != nil {
			t.Fatal(err)
		}
		old, _ = c.Seal("f", []byte("lama"))
		return nil
	})
	if err := platform.InTenantTx(ctx, owner, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		v, err := keys.CreateTenantKey(ctx, tx, s.TenantID)
		if v != 2 {
			t.Errorf("CreateTenantKey() version = %d, want 2", v)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_ = platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		c, err := keys.ForTenant(ctx, tx, s.TenantID)
		if err != nil {
			t.Fatal(err)
		}
		if c.KeyVersion() != 2 {
			t.Errorf("KeyVersion() = %d, want 2", c.KeyVersion())
		}
		if got, err := c.Open("f", old); err != nil || string(got) != "lama" {
			t.Errorf("Open(v1 value) = %q, %v", got, err)
		}
		return nil
	})
}
