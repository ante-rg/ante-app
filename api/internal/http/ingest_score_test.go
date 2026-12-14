package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apihttp "github.com/ante-rg/ante-app/api/internal/http"
)

const okScore = `{"score":%s,"reasons":[{"code":"deposits_30d","text":"t","weight":1}],"model_version":"baseline-rule-v0","last_event_order":4}`

func fakeScorer(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func replyJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}
}

func scoreServer(t *testing.T, scorerURL string, skipRanks bool, card ...string) *apihttp.Server {
	t.Helper()
	f := &fixture{SkipRanks: skipRanks}
	if len(card) > 0 {
		f.Card = card[0]
	}
	for i, v := range []float64{0.9, 0.8, 0.7, 0.6, 0.5, 0.4, 0.3, 0.2, 0.1, 0.05} {
		f.Players = append(f.Players, fxPlayer{ID: fmt.Sprintf("S%02d", i), Operator: "P1", LastDay: 2, Scores: []*float64{sc(v), sc(v), sc(v)}})
	}
	s := serve(t, f)
	if _, err := s.DB.Exec(context.Background(), `INSERT INTO operators (code, name) VALUES ('P3', 'P3')`); err != nil {
		t.Fatal(err)
	}
	s.ScorerURL = scorerURL
	s.ScorerTimeout = 100 * time.Millisecond
	return s
}

func countLive(t *testing.T, s *apihttp.Server) (n int) {
	t.Helper()
	if err := s.DB.QueryRow(context.Background(), `SELECT count(*) FROM live_scores`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestIngest_Scored200(t *testing.T) {
	var seen map[string]string
	url := fakeScorer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&seen)
		replyJSON(fmt.Sprintf(okScore, "0.9"))(w, r)
	})
	s := scoreServer(t, url, false)
	rec, m := ingest(t, s, "P3", batch("X01", 1, 2, 3, 4))
	if rec.Code != 200 || m["score"] != 0.9 || m["band"] != "high" || m["model_version"] != "baseline-rule-v0" ||
		m["accepted"] != 4.0 || m["last_event_order"] != 4.0 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	reasons, _ := m["reasons"].([]any)
	if len(reasons) != 1 || reasons[0].(map[string]any)["code"] != "deposits_30d" {
		t.Fatalf("reasons = %v", m["reasons"])
	}
	if seen["operator_code"] != "P3" || seen["player_id"] != "X01" {
		t.Fatalf("scorer saw %v", seen)
	}
	var player, version string
	var order int64
	var score float32
	if err := s.DB.QueryRow(context.Background(),
		`SELECT player_id, last_event_order, score, model_version FROM live_scores`).Scan(&player, &order, &score, &version); err != nil {
		t.Fatal(err)
	}
	if player != "X01" || order != 4 || score != 0.9 || version != "baseline-rule-v0" {
		t.Fatalf("row = %s %d %v %s", player, order, score, version)
	}
}

func TestIngest_ScoreBands(t *testing.T) {
	for _, c := range []struct {
		name, score, want string
		skipRanks         bool
	}{
		{"high", "0.95", "high", false},
		{"elevated", "0.85", "elevated", false},
		{"low", "0.5", "low", false},
		{"null", "null", "insufficient_data", false},
		{"no ranking", "0.9", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := scoreServer(t, fakeScorer(t, replyJSON(fmt.Sprintf(okScore, c.score))), c.skipRanks)
			rec, m := ingest(t, s, "P3", batch("X01", 1))
			if rec.Code != 200 {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
			got, present := m["band"]
			if c.want == "" && present || c.want != "" && got != c.want {
				t.Fatalf("band = %v (present %v), want %q: %s", got, present, c.want, rec.Body)
			}
			if c.score == "null" && m["score"] != nil {
				t.Fatalf("score = %v", m["score"])
			}
		})
	}
}

func TestIngest_ScorerFailures(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"status 500": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) },
		"not json":   replyJSON("not json"),
		"score high": replyJSON(fmt.Sprintf(okScore, "1.5")),
		"reasons":    replyJSON(`{"score":0.5,"reasons":"x","model_version":"v","last_event_order":1}`),
		"no score":   replyJSON(`{"reasons":[],"model_version":"baseline-rule-v0","last_event_order":1}`),
		"score str":  replyJSON(fmt.Sprintf(okScore, `"x"`)),
		"no last":    replyJSON(`{"score":0.5,"reasons":[],"model_version":"baseline-rule-v0"}`),
		"slow": func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			replyJSON(fmt.Sprintf(okScore, "0.5"))(w, r)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := scoreServer(t, fakeScorer(t, h), false)
			rec, m := ingest(t, s, "P3", batch("X01", 1, 2))
			if v, ok := m["score"]; rec.Code != 503 || !ok || v != nil {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
			if n, _ := countEvents(t, s, "X01"); n != 2 {
				t.Fatalf("events = %d", n)
			}
			if n := countLive(t, s); n != 0 {
				t.Fatalf("live_scores = %d", n)
			}
		})
	}
}

func TestIngest_ScorerFailureLogNoPlayer(t *testing.T) {
	buf := captureLog(t)
	s := scoreServer(t, fakeScorer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }), false)
	ingest(t, s, "P3", batch("X-SECRET-77", 1))
	log := buf.String()
	if !strings.Contains(log, "scorer call failed") || !strings.Contains(log, "status 500") {
		t.Fatalf("log = %s", log)
	}
	if strings.Contains(log, "X-SECRET-77") {
		t.Fatalf("player id leaked: %s", log)
	}
}

func TestIngest_UsesScorerLastEventOrder(t *testing.T) {
	body := strings.Replace(fmt.Sprintf(okScore, "0.9"), `"last_event_order":4`, `"last_event_order":99`, 1)
	s := scoreServer(t, fakeScorer(t, replyJSON(body)), false)
	rec, m := ingest(t, s, "P3", batch("X01", 1, 2, 3, 4))
	if rec.Code != 200 || m["last_event_order"] != 99.0 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	var order int64
	if err := s.DB.QueryRow(context.Background(), `SELECT last_event_order FROM live_scores`).Scan(&order); err != nil || order != 99 {
		t.Fatalf("order = %d, err %v", order, err)
	}
}

func TestIngest_BandWithOddCard(t *testing.T) {
	for name, card := range map[string]string{
		"no default_day":    `{"model_version":"test-v0"}`,
		"default_day clamp": `{"model_version":"test-v0","default_day":999}`,
	} {
		t.Run(name, func(t *testing.T) {
			s := scoreServer(t, fakeScorer(t, replyJSON(fmt.Sprintf(okScore, "0.95"))), false, card)
			rec, m := ingest(t, s, "P3", batch("X01", 1))
			if rec.Code != 200 || m["band"] != "high" {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestIngest_NoModelNoBand(t *testing.T) {
	s := scoreServer(t, fakeScorer(t, replyJSON(fmt.Sprintf(okScore, "0.9"))), false)
	if _, err := s.DB.Exec(context.Background(), `DELETE FROM models`); err != nil {
		t.Fatal(err)
	}
	rec, m := ingest(t, s, "P3", batch("X01", 1))
	if _, present := m["band"]; rec.Code != 200 || present {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}
