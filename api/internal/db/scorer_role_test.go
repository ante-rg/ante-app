package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const scorerTestPassword = "it's;--"

func scorerConn(ctx context.Context, pool *pgxpool.Pool, password string) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(pool.Config().ConnString())
	if err != nil {
		return nil, err
	}
	cfg.User = "ante_scorer"
	cfg.Password = password
	return pgx.ConnectConfig(ctx, cfg)
}

func roleCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_roles`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestScorerRole_Privileges(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	has := func(table, priv string) bool {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT has_table_privilege('ante_scorer', $1, $2)`, table, priv).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !has("events", "SELECT") {
		t.Error("ante_scorer cannot SELECT events")
	}
	for _, p := range []string{"INSERT", "UPDATE", "DELETE"} {
		if has("events", p) {
			t.Errorf("ante_scorer has %s on events", p)
		}
	}
	for _, tbl := range []string{"live_scores", "reviews", "operators", "players"} {
		if has(tbl, "SELECT") || has(tbl, "INSERT") {
			t.Errorf("ante_scorer has access to %s", tbl)
		}
	}
}

func TestSetScorerPassword_LoginAndReadOnly(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	before := roleCount(t, pool)
	if err := SetScorerPassword(ctx, pool, scorerTestPassword); err != nil {
		t.Fatal(err)
	}
	conn, err := scorerConn(ctx, pool, scorerTestPassword)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var n int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM events`).Scan(&n); err != nil {
		t.Fatalf("select events: %v", err)
	}
	_, err = conn.Exec(ctx, `INSERT INTO events (operator_code, player_id, event_order, payload) VALUES ('P1', 'S1', 1, '{}')`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("insert err = %v, want SQLSTATE 42501", err)
	}
	if after := roleCount(t, pool); after != before {
		t.Fatalf("roles %d -> %d, want unchanged", before, after)
	}
}

func TestSetScorerPassword_NoSettingLeak(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	var want string
	if err := pool.QueryRow(ctx, `SHOW log_statement`).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if err := SetScorerPassword(ctx, pool, scorerTestPassword); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var got string
	if err := conn.QueryRow(ctx, `SHOW log_statement`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("log_statement = %q, want %q", got, want)
	}
}

func TestSetScorerPassword_EmptyIsNoop(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	if err := SetScorerPassword(ctx, pool, ""); err != nil {
		t.Fatal(err)
	}
	if conn, err := scorerConn(ctx, pool, "anything"); err == nil {
		_ = conn.Close(ctx)
		t.Fatal("login succeeded without a password set")
	}
}

func TestMigrate_LiveScoresTable(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	const q = `INSERT INTO live_scores (player_id, last_event_order, score, reasons, model_version)
		VALUES ('S1', 1, $1, '[]', 'm')`
	_, err := pool.Exec(ctx, q, 1.5)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("score 1.5 err = %v, want 23514", err)
	}
	if _, err := pool.Exec(ctx, q, nil); err != nil {
		t.Fatalf("null score: %v", err)
	}
}
