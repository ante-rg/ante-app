package db

import (
	"cmp"
	"context"
	"crypto/md5"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ante-rg/ante-app/api/internal/store"
)

type rankRow struct {
	PlayerID  string
	Rank      int
	QueueSize int
	Band      string
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func seedModel(t *testing.T, pool *pgxpool.Pool, version string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO models (model_version, card) VALUES ($1, '{}')`, version)
}

func seedScore(t *testing.T, pool *pgxpool.Pool, version, operator, player string, day int, score float64) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO operators (code, name) VALUES ($1, $1) ON CONFLICT DO NOTHING`, operator)
	mustExec(t, pool, `INSERT INTO players (player_id, operator_code, first_day, last_day, session_count, deposit_count)
		VALUES ($1, $2, 0, 100, 0, 0) ON CONFLICT DO NOTHING`, player, operator)
	mustExec(t, pool, `INSERT INTO weekly_scores (model_version, player_id, day, score) VALUES ($1, $2, $3, $4)`,
		version, player, day, score)
}

func seedBrand(t *testing.T, pool *pgxpool.Pool, version, operator string, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		seedScore(t, pool, version, operator, fmt.Sprintf("%s-%02d", operator, i), 7, float64(n-i+1)/100)
	}
}

func fill(t *testing.T, pool *pgxpool.Pool, version string) {
	t.Helper()
	if _, err := store.New(pool).FillWeeklyRanks(context.Background(), version); err != nil {
		t.Fatal(err)
	}
}

func ranksOf(t *testing.T, pool *pgxpool.Pool, version, operator string, day int) []rankRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT player_id, rank, queue_size, band FROM weekly_ranks
		WHERE model_version = $1 AND operator_code = $2 AND day = $3 ORDER BY rank`, version, operator, day)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[rankRow])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func checkBrand(t *testing.T, got []rankRow, operator string, n, high, elevated int) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("%s: %d rows, want %d", operator, len(got), n)
	}
	for i, r := range got {
		band := "low"
		if i < high {
			band = "high"
		} else if i < high+elevated {
			band = "elevated"
		}
		want := rankRow{fmt.Sprintf("%s-%02d", operator, i+1), i + 1, n, band}
		if r != want {
			t.Errorf("row %d = %+v, want %+v", i, r, want)
		}
	}
}

func TestFillWeeklyRanks_PerBrand(t *testing.T) {
	pool := migrated(t)
	seedModel(t, pool, "m1")
	seedBrand(t, pool, "m1", "P1", 40)
	seedScore(t, pool, "m1", "P2", "P2-01", 7, 0.001)
	fill(t, pool, "m1")

	checkBrand(t, ranksOf(t, pool, "m1", "P1", 7), "P1", 40, 2, 6)
	checkBrand(t, ranksOf(t, pool, "m1", "P2", 7), "P2", 1, 1, 0)

	cut, err := store.New(pool).BandCutoffs(context.Background(),
		store.BandCutoffsParams{ModelVersion: "m1", Day: 7, OperatorCode: "P2"})
	if err != nil || !cut.HighMin.Valid || cut.HighMin.Float32 != 0.001 || cut.ElevatedMin.Valid {
		t.Errorf("P2 cut-offs = %+v, err=%v, want high 0.001 and no elevated", cut, err)
	}
}

func TestFillWeeklyRanks_RoundsUp(t *testing.T) {
	pool := migrated(t)
	seedModel(t, pool, "m1")
	seedBrand(t, pool, "m1", "P1", 21)
	fill(t, pool, "m1")

	checkBrand(t, ranksOf(t, pool, "m1", "P1", 7), "P1", 21, 2, 3)
}

func TestFillWeeklyRanks_ZeroScoreIsLow(t *testing.T) {
	pool := migrated(t)
	seedModel(t, pool, "m1")
	seedScore(t, pool, "m1", "P1", "P1-01", 7, 0)
	fill(t, pool, "m1")

	checkBrand(t, ranksOf(t, pool, "m1", "P1", 7), "P1", 1, 0, 0)
	cut, err := store.New(pool).BandCutoffs(context.Background(),
		store.BandCutoffsParams{ModelVersion: "m1", Day: 7, OperatorCode: "P1"})
	if err != nil || cut.HighMin.Valid || cut.ElevatedMin.Valid {
		t.Errorf("cut-offs = %+v, err=%v, want none", cut, err)
	}
}

func TestFillWeeklyRanks_ZeroScoresInTopShare(t *testing.T) {
	pool := migrated(t)
	seedModel(t, pool, "m1")
	for i := 1; i <= 40; i++ {
		score := 0.0
		if i <= 2 {
			score = 0.5
		}
		seedScore(t, pool, "m1", "P1", fmt.Sprintf("P1-%02d", i), 7, score)
	}
	fill(t, pool, "m1")

	got := map[string]int{}
	for _, r := range ranksOf(t, pool, "m1", "P1", 7) {
		got[r.Band]++
	}
	if got["high"] != 2 || got["elevated"] != 0 || got["low"] != 38 {
		t.Errorf("bands = %v, want 2 high and 38 low", got)
	}
}

func TestFillWeeklyRanks_Ties(t *testing.T) {
	pool := migrated(t)
	seedModel(t, pool, "m1")
	ids := []string{"S1", "S2", "S3", "S4", "S5", "S6"}
	days := []int{7, 14}
	for _, day := range days {
		for _, id := range ids {
			seedScore(t, pool, "m1", "P1", id, day, 0.5)
		}
	}
	fill(t, pool, "m1")

	for _, day := range days {
		key := func(id string) string { return fmt.Sprintf("%x", md5.Sum(fmt.Appendf(nil, "%s:%d", id, day))) }
		want := slices.SortedFunc(slices.Values(ids), func(a, b string) int { return cmp.Compare(key(a), key(b)) })
		var got []string
		for _, r := range ranksOf(t, pool, "m1", "P1", day) {
			got = append(got, r.PlayerID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("day %d order = %v, want %v", day, got, want)
		}
	}
}

func TestFillWeeklyRanks_OtherVersionUntouched(t *testing.T) {
	pool := migrated(t)
	seedModel(t, pool, "m1")
	seedModel(t, pool, "m2")
	seedScore(t, pool, "m1", "P1", "S1", 7, 0.3)
	seedScore(t, pool, "m1", "P1", "S2", 7, 0.4)
	seedScore(t, pool, "m2", "P1", "S1", 7, 0.7)
	check := func(version string, want int) {
		t.Helper()
		if n := len(ranksOf(t, pool, version, "P1", 7)); n != want {
			t.Errorf("%s rows = %d, want %d", version, n, want)
		}
	}
	fill(t, pool, "m1")
	check("m1", 2)
	check("m2", 0)
	fill(t, pool, "m2")
	check("m2", 1)
	mustExec(t, pool, `DELETE FROM models WHERE model_version = 'm1'`)
	check("m1", 0)
	check("m2", 1)
}
