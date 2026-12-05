package fieldcrypt

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func randomKey(t testing.TB) []byte {
	t.Helper()
	k := make([]byte, KeySize)
	if _, err := rand.Read(k); err != nil {
		t.Fatal(err)
	}
	return k
}

func testCipher(t testing.TB, tenantID uuid.UUID, roots map[uint32][]byte) *TenantCipher {
	t.Helper()
	c, err := newTenantCipher(tenantID, roots)
	if err != nil {
		t.Fatalf("newTenantCipher() error = %v", err)
	}
	return c
}

func TestSealOpen(t *testing.T) {
	tenantA, tenantB := uuid.New(), uuid.New()
	root := randomKey(t)
	a := testCipher(t, tenantA, map[uint32][]byte{1: root})

	plain := []byte("3174012345670012")
	ct, err := a.Seal("employees.nik", plain)
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	if bytes.Contains(ct, plain) {
		t.Fatal("ciphertext contains the plaintext")
	}

	got, err := a.Open("employees.nik", ct)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("Open() = %q, %v; want %q", got, err, plain)
	}

	ct2, _ := a.Seal("employees.nik", plain)
	if bytes.Equal(ct, ct2) {
		t.Error("two seals of the same value are equal; nonce not random")
	}

	tests := []struct {
		name  string
		c     *TenantCipher
		field string
		ct    []byte
	}{
		{name: "other field", c: a, field: "employees.npwp", ct: ct},
		// Same root key, other tenant: the tenant id in the AAD must still
		// make it fail.
		{name: "other tenant", c: testCipher(t, tenantB, map[uint32][]byte{1: root}), field: "employees.nik", ct: ct},
		{name: "tampered", c: a, field: "employees.nik", ct: append(bytes.Clone(ct[:len(ct)-1]), ct[len(ct)-1]^1)},
		{name: "truncated", c: a, field: "employees.nik", ct: ct[:headerSize-1]},
		{name: "bad format", c: a, field: "employees.nik", ct: append([]byte{0x7f}, ct[1:]...)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.c.Open(tc.field, tc.ct); !errors.Is(err, ErrDecrypt) {
				t.Errorf("Open() error = %v, want ErrDecrypt", err)
			}
		})
	}
}

func TestSealNilStaysNil(t *testing.T) {
	c := testCipher(t, uuid.New(), map[uint32][]byte{1: randomKey(t)})
	ct, err := c.Seal("users.totp_secret", nil)
	if err != nil || ct != nil {
		t.Fatalf("Seal(nil) = %v, %v; want nil, nil", ct, err)
	}
	pt, err := c.Open("users.totp_secret", nil)
	if err != nil || pt != nil {
		t.Fatalf("Open(nil) = %v, %v; want nil, nil", pt, err)
	}
}

func TestKeyRotation(t *testing.T) {
	tenantID := uuid.New()
	v1, v2 := randomKey(t), randomKey(t)
	old := testCipher(t, tenantID, map[uint32][]byte{1: v1})
	rotated := testCipher(t, tenantID, map[uint32][]byte{1: v1, 2: v2})

	ctOld, _ := old.Seal("f", []byte("x"))
	if got, err := rotated.Open("f", ctOld); err != nil || string(got) != "x" {
		t.Fatalf("rotated.Open(v1 value) = %q, %v", got, err)
	}
	if rotated.KeyVersion() != 2 {
		t.Errorf("KeyVersion() = %d, want 2", rotated.KeyVersion())
	}
	ctNew, _ := rotated.Seal("f", []byte("y"))
	if _, err := old.Open("f", ctNew); !errors.Is(err, ErrUnknownKeyVersion) {
		t.Errorf("old.Open(v2 value) error = %v, want ErrUnknownKeyVersion", err)
	}
	if !bytes.Equal(old.BlindIndex("f", []byte("x")), rotated.BlindIndex("f", []byte("x"))) {
		t.Error("blind index changed after adding a key version")
	}
}

func TestBlindIndex(t *testing.T) {
	root := randomKey(t)
	a := testCipher(t, uuid.New(), map[uint32][]byte{1: root})
	b := testCipher(t, uuid.New(), map[uint32][]byte{1: root})
	v := []byte("0123456789012345")

	if !bytes.Equal(a.BlindIndex("entities.npwp", v), a.BlindIndex("entities.npwp", v)) {
		t.Error("blind index is not deterministic")
	}
	if bytes.Equal(a.BlindIndex("entities.npwp", v), a.BlindIndex("employees.npwp", v)) {
		t.Error("blind index equal across fields")
	}
	if bytes.Equal(a.BlindIndex("entities.npwp", v), b.BlindIndex("entities.npwp", v)) {
		t.Error("blind index equal across tenants")
	}
	if bytes.Contains(a.BlindIndex("entities.npwp", v), v) {
		t.Error("blind index contains the value")
	}
}

func TestNewTenantCipherErrors(t *testing.T) {
	if _, err := newTenantCipher(uuid.New(), nil); !errors.Is(err, ErrNoTenantKey) {
		t.Errorf("no keys: error = %v, want ErrNoTenantKey", err)
	}
	if _, err := newTenantCipher(uuid.New(), map[uint32][]byte{1: []byte("short")}); err == nil {
		t.Error("short key: error = nil")
	}
}

// BenchmarkOpenPayrollRun opens the encrypted amounts of a 2,000-employee
// run: 2,000 items with 6 amount fields and 15 lines each.
func BenchmarkOpenPayrollRun(b *testing.B) {
	c := testCipher(b, uuid.New(), map[uint32][]byte{1: randomKey(b)})
	const values = 2000 * (6 + 15)
	ct, _ := c.Seal("payroll_item_lines.amount", []byte("12500000"))
	b.ReportAllocs()
	for b.Loop() {
		for range values {
			if _, err := c.Open("payroll_item_lines.amount", ct); err != nil {
				b.Fatal(err)
			}
		}
	}
}
