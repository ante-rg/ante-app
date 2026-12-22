package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ante-rg/ante-app/api/internal/artifacts"
)

func export(t *testing.T, lastDay int) string {
	t.Helper()
	dir := t.TempDir()
	batch := filepath.Join(dir, "b1")
	day := func(d int, clock string) string {
		return time.Date(2021, 11, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, d).Format("2006-01-02") + "T" + clock + "Z"
	}
	events := map[string][]string{
		"1/9911223344": {
			"1,1," + day(0, "03:00:00") + ",ROUND,g,60,30,,100,REAL",
			"2,2," + day(0, "03:01:40") + ",DepositWithdraw,g,,,50,150,REAL",
			"3,3," + day(lastDay, "12:00:00") + ",ROUND,g,1,0,,95,REAL",
			"4,4," + day(lastDay, "12:10:00") + ",ROUND,g,1,0,,90,REAL",
		},
		"2/1":    {"1,1," + day(1, "10:00:00") + ",ROUND,g,1,0,,10,REAL", "2,2," + day(1, "10:01:00") + ",ROUND,g,1,0,,10,REAL"},
		"3/1":    {"1,1," + day(0, "10:00:00") + ",ROUND,g,1,0,,10,REAL"},
		"4/1":    {"1,1," + day(0, "10:00:00") + ",ROUND,g,1,0,,10,REAL"},
		"4455/1": {"1,1," + day(0, "10:00:00") + ",ROUND,g,1,0,,10,REAL"},
		"4455/2": {"1,1," + day(0, "10:00:00") + ",ROUND,g,1,0,,10,REAL"},
	}
	list := "file,net_id,player_id,currency,currency_basis\n"
	for k, rows := range events {
		net, player, _ := strings.Cut(k, "/")
		rel := filepath.Join("csv", net, player+".csv")
		currency := "EUR"
		if k == "4455/2" {
			currency = "RUB"
		}
		list += rel + "," + net + "," + player + "," + currency + ",x\n"
		body := "player_id,event_id,event_order,timestamp,event_type,game_id,bet_amount,win_amount,amount,balance_after,funding_source\n"
		for _, row := range rows {
			body += player + "," + row + "\n"
		}
		write(t, filepath.Join(batch, rel), body)
	}
	write(t, filepath.Join(batch, "account_currency.csv"), list)
	return dir
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readCard(t *testing.T, out string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, "model_card.json"))
	if err != nil {
		t.Fatal(err)
	}
	var card map[string]any
	if err := json.Unmarshal(b, &card); err != nil {
		t.Fatal(err)
	}
	return card
}

func TestRun_WritesValidArtifacts(t *testing.T) {
	in := export(t, 5)
	out := filepath.Join(t.TempDir(), "tsi-test-v0")
	var stderr bytes.Buffer
	if err := run([]string{"-in", in, "-out", out}, &stderr); err != nil {
		t.Fatal(err)
	}
	card := readCard(t, out)
	if card["synthetic"] != false || card["model_version"] != "tsi-test-v0" || card["dataset_version"] != "ANTE financial CSV v4 (2026-11-23)" {
		t.Errorf("card = %v", card)
	}
	if m, ok := card["metrics"].([]any); !ok || len(m) != 0 {
		t.Errorf("metrics = %#v, want []", card["metrics"])
	}
	limits, _ := card["limits"].([]any)
	found := false
	for _, l := range limits {
		found = found || strings.Contains(l.(string), "eur-nbk-2026-11-26-v1")
	}
	if !found {
		t.Errorf("limits = %v, want the fixed-rate snapshot entry", limits)
	}
	if card["default_day"] != float64(7) {
		t.Errorf("default_day = %v, want 7", card["default_day"])
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	parquets := 0
	for _, l := range lines {
		if strings.Contains(l, ".parquet ") && strings.HasSuffix(l, " rows") {
			parquets++
		}
	}
	if parquets != 6 {
		t.Errorf("stderr = %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "players.parquet 6 rows") || strings.Contains(stderr.String(), "skipped") {
		t.Errorf("RUB account must be kept and nothing skipped: %q", stderr.String())
	}
	logged := strings.NewReplacer(in, "", out, "").Replace(stderr.String())
	for _, id := range []string{"9911223344", "4455"} {
		if strings.Contains(logged, id) {
			t.Errorf("stderr leaks operator id %s: %q", id, logged)
		}
	}
	files, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 7 {
		t.Errorf("%d files in output, want 6 parquet + model_card.json", len(files))
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(out, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"9911223344", "4455"} {
			if bytes.Contains(b, []byte(id)) {
				t.Errorf("%s contains operator id %s", f.Name(), id)
			}
		}
	}
	folder, err := artifacts.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := folder.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRun_DefaultDayIsLastCutoff(t *testing.T) {
	out := filepath.Join(t.TempDir(), "v0")
	var stderr bytes.Buffer
	if err := run([]string{"-in", export(t, 300), "-out", out}, &stderr); err != nil {
		t.Fatal(err)
	}
	card := readCard(t, out)
	if card["default_day"] != float64(301) || card["day_zero"] != "2021-11-01" {
		t.Errorf("default_day = %v, day_zero = %v, want 301 and 2021-11-01", card["default_day"], card["day_zero"])
	}
	limits, _ := card["limits"].([]any)
	for _, want := range []string{
		"Look-back windows of 7 and 30 days start 1 hour earlier than the protocol's, because activity is stored per day.",
		"In a queue of fewer than 20 players the high band can be one player, which is more than 5% of the queue, so an early high date can come from a small queue.",
		"The default week, 29 August 2022, has no complete 30-day follow-up in the data and is outside the evaluation.",
	} {
		if !slices.Contains(limits, any(want)) {
			t.Errorf("limits lack %q", want)
		}
	}
	if strings.Contains(stderr.String(), "review_sample.parquet 0 rows") {
		t.Errorf("review_sample empty: %q", stderr.String())
	}
	folder, err := artifacts.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := folder.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRun_NoEligiblePlayer(t *testing.T) {
	in := export(t, 5)
	files, err := filepath.Glob(filepath.Join(in, "b1", "csv", "*", "*.csv"))
	if err != nil || len(files) == 0 {
		t.Fatalf("files %v: %v", files, err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		write(t, f, strings.NewReplacer(",ROUND,", ",status,", ",DepositWithdraw,", ",status,").Replace(string(b)))
	}
	out := filepath.Join(t.TempDir(), "v0")
	err = run([]string{"-in", in, "-out", out}, &bytes.Buffer{})
	if err == nil || err.Error() != "no player is eligible at any cutoff" {
		t.Fatalf("err = %v", err)
	}
	if _, serr := os.Stat(out); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("output folder exists: %v", serr)
	}
}

func TestMoveIntoPlace(t *testing.T) {
	newTmp := func(t *testing.T) string {
		tmp := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmp, "new.txt"), []byte("n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return tmp
	}
	t.Run("missing target", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "out")
		if err := moveIntoPlace(newTmp(t), dir); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "new.txt")); err != nil {
			t.Error(err)
		}
	})
	t.Run("empty target", func(t *testing.T) {
		dir := t.TempDir()
		if err := moveIntoPlace(newTmp(t), dir); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "new.txt")); err != nil {
			t.Error(err)
		}
	})
	t.Run("non-empty target", func(t *testing.T) {
		dir := t.TempDir()
		keep := filepath.Join(dir, "keep.txt")
		if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := moveIntoPlace(newTmp(t), dir)
		if err == nil || !strings.Contains(err.Error(), "delete it first") {
			t.Fatalf("err = %v", err)
		}
		if _, statErr := os.Stat(keep); statErr != nil {
			t.Error("existing file was deleted")
		}
	})
}

func TestRun_RefusesNonEmptyOut(t *testing.T) {
	out := t.TempDir()
	keep := filepath.Join(out, "keep.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"-in", export(t, 5), "-out", out}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "delete it first") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(keep); statErr != nil {
		t.Error("existing file was touched")
	}
}

func TestRun_RequiresIn(t *testing.T) {
	out := filepath.Join(t.TempDir(), "v0")
	if err := run([]string{"-out", out}, &bytes.Buffer{}); err == nil {
		t.Error("want error without -in")
	}
	err := run([]string{"-in", t.TempDir(), "-out", out}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no batch folder") {
		t.Errorf("err = %v, want no batch folder", err)
	}
}
