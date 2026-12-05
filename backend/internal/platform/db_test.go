package platform_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

// fakeTx records whether Commit or Rollback ran. Embedding pgx.Tx satisfies
// the rest of the interface; calling any other method panics, which is fine
// because InTx only commits and rolls back.
type fakeTx struct {
	pgx.Tx
	commitErr  error
	committed  bool
	rolledBack bool
}

func (f *fakeTx) Commit(context.Context) error {
	if f.commitErr != nil {
		return f.commitErr
	}
	f.committed = true
	return nil
}

func (f *fakeTx) Rollback(context.Context) error {
	if f.committed {
		return pgx.ErrTxClosed
	}
	f.rolledBack = true
	return nil
}

type fakeBeginner struct {
	tx       *fakeTx
	beginErr error
}

func (f *fakeBeginner) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return f.tx, nil
}

func TestInTx(t *testing.T) {
	errFn := errors.New("fn failed")
	errCommit := errors.New("commit failed")
	errBegin := errors.New("begin failed")

	tests := []struct {
		name           string
		beginErr       error
		commitErr      error
		fnErr          error
		wantErr        error
		wantCommitted  bool
		wantRolledBack bool
	}{
		{name: "commits on success", wantCommitted: true},
		{name: "rolls back when fn fails", fnErr: errFn, wantErr: errFn, wantRolledBack: true},
		{name: "rolls back when commit fails", commitErr: errCommit, wantErr: errCommit, wantRolledBack: true},
		{name: "returns begin error", beginErr: errBegin, wantErr: errBegin},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tx := &fakeTx{commitErr: tc.commitErr}
			db := &fakeBeginner{tx: tx, beginErr: tc.beginErr}

			err := platform.InTx(t.Context(), db, pgx.TxOptions{}, func(pgx.Tx) error { return tc.fnErr })

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("InTx() error = %v, want %v", err, tc.wantErr)
			}
			if tx.committed != tc.wantCommitted {
				t.Errorf("committed = %v, want %v", tx.committed, tc.wantCommitted)
			}
			if tx.rolledBack != tc.wantRolledBack {
				t.Errorf("rolledBack = %v, want %v", tx.rolledBack, tc.wantRolledBack)
			}
		})
	}
}

func TestInTxRollsBackAndRepanics(t *testing.T) {
	tx := &fakeTx{}
	db := &fakeBeginner{tx: tx}

	defer func() {
		if p := recover(); p != "boom" {
			t.Errorf("recovered %v, want boom", p)
		}
		if !tx.rolledBack || tx.committed {
			t.Errorf("rolledBack = %v, committed = %v, want rollback only", tx.rolledBack, tx.committed)
		}
	}()

	_ = platform.InTx(t.Context(), db, pgx.TxOptions{}, func(pgx.Tx) error { panic("boom") })
}

// TestInTxPostgres runs against a real database when TEST_DATABASE_URL is
// set (CI sets it; locally `make test` reads it from .env).
func TestInTxPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	pool, err := platform.NewPool(ctx, url)
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}
	t.Cleanup(pool.Close)

	// A temp table lives for one session, so pin a single connection.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	t.Cleanup(conn.Release)

	if _, err := conn.Exec(ctx, "CREATE TEMP TABLE intx_probe (v int)"); err != nil {
		t.Fatalf("create temp table: %v", err)
	}

	insert := func(v int, fnErr error) error {
		return platform.InTx(ctx, conn, pgx.TxOptions{}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO intx_probe (v) VALUES ($1)", v); err != nil {
				return err
			}
			return fnErr
		})
	}

	if err := insert(1, nil); err != nil {
		t.Fatalf("committed insert: %v", err)
	}
	if err := insert(2, errors.New("abort")); err == nil {
		t.Fatal("aborted insert returned nil error")
	}

	rows, err := conn.Query(ctx, "SELECT v FROM intx_probe ORDER BY v")
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(got) != 1 || got[0] != 1 {
		t.Errorf("rows = %v, want [1]", got)
	}
}

func TestNewPoolRejectsBadURL(t *testing.T) {
	_, err := platform.NewPool(t.Context(), "postgres://user:s3cret@host:notaport/db")
	if err == nil {
		t.Fatal("NewPool() error = nil, want parse error")
	}
	if got := err.Error(); strings.Contains(got, "s3cret") {
		t.Errorf("error leaks the password: %q", got)
	}
}
