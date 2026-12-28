package db

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/ante-rg/ante-app/api/internal/store"
	"github.com/ante-rg/ante-app/api/internal/testdb"
	"github.com/ante-rg/ante-app/api/migrations"
)

func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := Open(ctx, testdb.Start(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

func seed(t *testing.T, tx pgx.Tx) {
	t.Helper()
	stmts := []string{
		`INSERT INTO operators (code, name) VALUES ('P1', 'P1')`,
		`INSERT INTO players (player_id, operator_code, first_day, last_day, session_count, deposit_count)
		 VALUES ('S001', 'P1', 0, 20, 1, 1)`,
		`INSERT INTO models (model_version, card, is_active) VALUES ('test-v0', '{}', true)`,
		`INSERT INTO weekly_scores (model_version, player_id, day, score) VALUES
		 ('test-v0', 'S001', 7, 0.2), ('test-v0', 'S001', 14, 0.9)`,
		`INSERT INTO weekly_ranks (model_version, day, player_id, operator_code, score, rank, queue_size, band)
		 VALUES ('test-v0', 7, 'S001', 'P1', 0.2, 1, 1, 'high')`,
		`INSERT INTO daily_activity (player_id, day, deposits_n, deposits_eur, sessions_n, play_minutes,
		 net_result_eur, chase_sessions_n)
		 VALUES ('S001', 1, 1, 50, 1, 30, -20, 0)`,
		`INSERT INTO sessions (player_id, session_no, day, duration_s, deposits_n, deposits_eur,
		 net_result_eur, is_chase) VALUES ('S001', 1, 1, 1800, 1, 50, -20, false)`,
		`INSERT INTO rule_flags (player_id, day, rule_id, rule_text) VALUES ('S001', 2, 'R1', 'test rule')`,
		`INSERT INTO review_sample (model_version, player_id, source, position, as_of_day)
		 VALUES ('test-v0', 'S001', 'model', 1, 7)`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(context.Background(), s); err != nil {
			t.Fatalf("seed %q: %v", s, err)
		}
	}
}

func TestMigrate_FreshDatabase(t *testing.T) {
	ctx := context.Background()
	pool, err := Open(ctx, testdb.Start(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, pool); err != nil {
			t.Fatalf("migrate call %d: %v", i+1, err)
		}
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up after down: %v", err)
	}
}

func TestSchema(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)

	inTx := func(t *testing.T, f func(tx pgx.Tx)) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		seed(t, tx)
		f(tx)
	}
	count := func(t *testing.T, tx pgx.Tx, q string) int {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}

	t.Run("tables", func(t *testing.T) {
		rows, err := pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public'`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"operators", "players", "models", "weekly_scores", "daily_activity", "sessions",
			"rule_flags", "review_sample", "audit_log", "weekly_ranks", "reviews", "events", "live_scores", "goose_db_version"}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("tables = %v, want %v", got, want)
		}
	})

	t.Run("rejects", func(t *testing.T) {
		cases := []struct{ name, sql, sqlstate string }{
			{"second active model", `INSERT INTO models (model_version, card, is_active) VALUES ('test-v1', '{}', true)`, "23505"},
			{"score above 1", `INSERT INTO weekly_scores (model_version, player_id, day, score) VALUES ('test-v0', 'S001', 21, 1.5)`, "23514"},
			{"null score", `INSERT INTO weekly_scores (model_version, player_id, day, score) VALUES ('test-v0', 'S001', 21, NULL)`, "23502"},
			{"day zero", `INSERT INTO weekly_scores (model_version, player_id, day, score) VALUES ('test-v0', 'S001', 0, 0.5)`, "23514"},
			{"not a cutoff", `INSERT INTO weekly_scores (model_version, player_id, day, score) VALUES ('test-v0', 'S001', 8, 0.5)`, "23514"},
			{"first day after last day", `INSERT INTO players (player_id, operator_code, first_day, last_day, session_count, deposit_count) VALUES ('S003', 'P1', 1, 0, 0, 0)`, "23514"},
			{"bad source", `WITH p AS (
				INSERT INTO players (player_id, operator_code, first_day, last_day, session_count, deposit_count)
				VALUES ('S002', 'P1', 0, 0, 0, 0) RETURNING player_id)
				INSERT INTO review_sample (model_version, player_id, source, position, as_of_day)
				SELECT 'test-v0', player_id, 'other', 2, 7 FROM p`, "23514"},
			{"duplicate position", `WITH p AS (
				INSERT INTO players (player_id, operator_code, first_day, last_day, session_count, deposit_count)
				VALUES ('S002', 'P1', 0, 0, 0, 0) RETURNING player_id)
				INSERT INTO review_sample (model_version, player_id, source, position, as_of_day)
				SELECT 'test-v0', player_id, 'rules', 1, 7 FROM p`, "23505"},
			{"sample week not a cutoff", `UPDATE review_sample SET as_of_day = 8`, "23514"},
			{"unknown operator", `INSERT INTO players (player_id, operator_code, first_day, last_day, session_count, deposit_count) VALUES ('S003', 'P9', 0, 0, 0, 0)`, "23503"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				inTx(t, func(tx pgx.Tx) {
					sp, err := tx.Begin(ctx)
					if err != nil {
						t.Fatal(err)
					}
					_, err = sp.Exec(ctx, c.sql)
					_ = sp.Rollback(ctx)
					var pgErr *pgconn.PgError
					if !errors.As(err, &pgErr) {
						t.Fatalf("err = %v, want PgError %s", err, c.sqlstate)
					}
					if pgErr.Code != c.sqlstate {
						t.Fatalf("sqlstate = %s (%v), want %s", pgErr.Code, pgErr, c.sqlstate)
					}
				})
			})
		}
	})

	t.Run("cascade_model", func(t *testing.T) {
		inTx(t, func(tx pgx.Tx) {
			if _, err := tx.Exec(ctx, `DELETE FROM models WHERE model_version = 'test-v0'`); err != nil {
				t.Fatal(err)
			}
			for _, tbl := range []string{"weekly_scores", "review_sample", "weekly_ranks"} {
				if n := count(t, tx, `SELECT count(*) FROM `+tbl); n != 0 {
					t.Errorf("%s has %d rows, want 0", tbl, n)
				}
			}
		})
	})

	t.Run("cascade_player", func(t *testing.T) {
		inTx(t, func(tx pgx.Tx) {
			if _, err := tx.Exec(ctx, `DELETE FROM players WHERE player_id = 'S001'`); err != nil {
				t.Fatal(err)
			}
			for _, tbl := range []string{"weekly_scores", "daily_activity", "sessions", "rule_flags", "review_sample", "weekly_ranks"} {
				if n := count(t, tx, `SELECT count(*) FROM `+tbl+` WHERE player_id = 'S001'`); n != 0 {
					t.Errorf("%s has %d rows, want 0", tbl, n)
				}
			}
		})
	})

	t.Run("get_active_model", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		if _, err := store.New(tx).GetActiveModel(ctx); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("no models: want pgx.ErrNoRows, got %v", err)
		}

		seed(t, tx)
		m, err := store.New(tx).GetActiveModel(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if m.ModelVersion != "test-v0" || string(m.Card) != "{}" {
			t.Fatalf("got %q card %q", m.ModelVersion, m.Card)
		}
	})
}

func atVersion5(t *testing.T) (*pgxpool.Pool, *goose.Provider) {
	t.Helper()
	ctx := context.Background()
	pool, err := Open(ctx, testdb.Start(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 5); err != nil {
		t.Fatalf("up to 5: %v", err)
	}
	return pool, p
}

func rowCount(t *testing.T, pool *pgxpool.Pool, from string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM `+from).Scan(&n); err != nil {
		t.Fatalf("%s: %v", from, err)
	}
	return n
}

func TestMigrate_WeeklyKeepsOperators(t *testing.T) {
	pool, p := atVersion5(t)
	for _, s := range []string{
		`INSERT INTO operators (code, name, api_key_hash) VALUES ('P1', 'P1', 'test-hash')`,
		`INSERT INTO events (operator_code, player_id, event_order, payload) VALUES ('P1', 'S001', 1, '{}')`,
		`INSERT INTO live_scores (player_id, last_event_order, score, reasons, model_version) VALUES ('S001', 1, 0.5, '[]', 'm')`,
		`INSERT INTO players (player_id, operator_code, last_day, session_count, deposit_count) VALUES ('S001', 'P1', 2, 1, 1)`,
		`INSERT INTO models (model_version, card, is_active) VALUES ('test-v0', '{}', true)`,
		`INSERT INTO daily_scores (model_version, player_id, day, score) VALUES ('test-v0', 'S001', 0, 0.2)`,
		`INSERT INTO sessions (player_id, session_no, start_day, duration_s, deposits_n, deposits_eur,
		 net_result_eur, is_night, is_chase) VALUES ('S001', 1, 1, 1800, 1, 50, -20, false, false)`,
	} {
		mustExec(t, pool, s)
	}
	if _, err := p.UpTo(context.Background(), 6); err != nil {
		t.Fatalf("up to 6: %v", err)
	}
	for from, want := range map[string]int{
		"operators WHERE api_key_hash = 'test-hash'": 1, "events": 1, "live_scores": 1,
		"players": 0, "models": 0, "sessions": 0,
	} {
		if n := rowCount(t, pool, from); n != want {
			t.Errorf("%s: %d rows, want %d", from, n, want)
		}
	}
}

func TestMigrate_WeeklyStopsOnReviews(t *testing.T) {
	pool, p := atVersion5(t)
	mustExec(t, pool, `INSERT INTO reviews (player_id, as_of_day, outcome, reviewer, blind, model_version)
		VALUES ('S001', 1, 'no_concern', 'reviewer@example.com', false, 'test-v0')`)
	if _, err := p.UpTo(context.Background(), 6); err == nil {
		t.Fatal("want error")
	}
	if n := rowCount(t, pool, "reviews"); n != 1 {
		t.Errorf("reviews = %d, want 1", n)
	}
	if n := rowCount(t, pool, "daily_scores"); n != 0 {
		t.Errorf("daily_scores = %d, want the empty table still there", n)
	}
}

func TestMigrate_WeeklyDownStopsOnReviews(t *testing.T) {
	pool, p := atVersion5(t)
	ctx := context.Background()
	if _, err := p.UpTo(ctx, 6); err != nil {
		t.Fatalf("up to 6: %v", err)
	}
	mustExec(t, pool, `INSERT INTO reviews (player_id, as_of_day, outcome, reviewer, blind, model_version)
		VALUES ('S001', 7, 'no_concern', 'reviewer@example.com', false, 'test-v0')`)
	if _, err := p.DownTo(ctx, 5); err == nil {
		t.Fatal("want error")
	}
	if n := rowCount(t, pool, "reviews"); n != 1 {
		t.Errorf("reviews = %d, want 1", n)
	}
	if n := rowCount(t, pool, "weekly_scores"); n != 0 {
		t.Errorf("weekly_scores = %d, want the empty table still there", n)
	}
}
