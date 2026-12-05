package fieldcrypt_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
)

func TestLocalWrapper(t *testing.T) {
	w, err := fieldcrypt.NewLocalWrapper("local:test", bytes.Repeat([]byte{7}, fieldcrypt.KeySize))
	if err != nil {
		t.Fatalf("NewLocalWrapper() error = %v", err)
	}
	key := bytes.Repeat([]byte{1}, fieldcrypt.KeySize)
	wrapped, err := w.Wrap(t.Context(), key, []byte("aad"))
	if err != nil {
		t.Fatalf("Wrap() error = %v", err)
	}
	if bytes.Contains(wrapped, key) {
		t.Fatal("wrapped key contains the key")
	}
	got, err := w.Unwrap(t.Context(), wrapped, []byte("aad"))
	if err != nil || !bytes.Equal(got, key) {
		t.Fatalf("Unwrap() = %x, %v", got, err)
	}
	if _, err := w.Unwrap(t.Context(), wrapped, []byte("other")); !errors.Is(err, fieldcrypt.ErrDecrypt) {
		t.Errorf("Unwrap(other aad) error = %v, want ErrDecrypt", err)
	}
	if _, err := fieldcrypt.NewLocalWrapper("x", []byte("short")); err == nil {
		t.Error("NewLocalWrapper(short) error = nil")
	}
}

func TestParseMasterKey(t *testing.T) {
	good := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, fieldcrypt.KeySize))
	if _, err := fieldcrypt.ParseMasterKey(good); err != nil {
		t.Errorf("ParseMasterKey(good) error = %v", err)
	}
	for _, bad := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := fieldcrypt.ParseMasterKey(bad); err == nil {
			t.Errorf("ParseMasterKey(%q) error = nil", bad)
		}
	}
}
