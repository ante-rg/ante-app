package http_test

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	apihttp "github.com/ante-rg/ante-app/api/internal/http"
)

func playerFixture() *fixture {
	ps := brand("S", "P1", 10, 0.49, 7, 14, 21, 28)
	s1 := &ps[0]
	s1.FirstDay = 1
	s1.Scores = map[int32]float64{7: 0.10, 14: 0.95, 21: 0.95, 28: 0.999}
	for _, w := range []int32{7, 14, 21} {
		s1.Reasons[w] = fmt.Sprintf(`[{"code":"c","text":"R%d","weight":0.6}]`, w)
	}
	s1.Reasons[28] = `[{"code":"x","text":"AFTER-CUTOFF","weight":0.9}]`
	bal := 250.0
	s1.Activity = []fxActivity{
		{Day: 5, DepositsN: 1, DepositsEUR: 100, SessionsN: 1, PlayMinutes: 30.5, NetResultEUR: -50, EndBalanceEUR: &bal},
		{Day: 14, DepositsN: 2, DepositsEUR: 200, SessionsN: 1, PlayMinutes: 45, NetResultEUR: -120},
		{Day: 20, DepositsN: 3, DepositsEUR: 300, SessionsN: 2, PlayMinutes: 90.25, NetResultEUR: -300, ChaseSessionsN: 1, NightSessionsN: 1},
		{Day: 21, DepositsN: 9, DepositsEUR: 9999, SessionsN: 1, PlayMinutes: 1, NetResultEUR: -1},
	}
	s1.Sessions = []fxSession{
		{SessionNo: 1, Day: 5, DurationS: 100, DepositsN: 1, DepositsEUR: 100},
		{SessionNo: 2, Day: 14, DurationS: 100, DepositsN: 2, DepositsEUR: 200},
		{SessionNo: 3, Day: 20, DurationS: 100, DepositsN: 3, DepositsEUR: 300},
		{SessionNo: 4, Day: 21, DurationS: 100, DepositsN: 4, DepositsEUR: 400},
	}
	s1.Flags = []int32{14}
	s1.OtherFlags = []fxFlag{{Day: 28, RuleID: "R_OTHER", Text: "OTHER-RULE-TEXT"}}
	ps[1].Flags = []int32{21}
	return &fixture{Players: append(ps,
		fxPlayer{ID: "S98", Operator: "P3", LastDay: 30, Scores: map[int32]float64{7: 0.2, 21: 0.4}},
		fxPlayer{
			ID: "S99", Operator: "P2", LastDay: 20, Scores: map[int32]float64{7: 0.3, 14: 0.3},
			Activity: []fxActivity{{Day: 2, DepositsN: 1}, {Day: 3, DepositsN: 1}}, Flags: []int32{7},
		},
		fxPlayer{ID: "S80", Operator: "P2", FirstDay: 14, LastDay: 20},
	)}
}

func num(t *testing.T, v any) float64 {
	t.Helper()
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("want number, got %T %v", v, v)
	}
	return f
}

func near(t *testing.T, name string, got any, want float64) {
	t.Helper()
	if math.Abs(num(t, got)-want) > 1e-4 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func eq(t *testing.T, name string, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func okGet(t *testing.T, s *apihttp.Server, path string) map[string]any {
	t.Helper()
	rec, body := get(t, s, path)
	if rec.Code != 200 {
		t.Fatalf("%s: code = %d %v", path, rec.Code, body)
	}
	return body
}

func TestPlayer(t *testing.T) {
	s := serve(t, playerFixture())
	t.Run("TestPlayer_Case", func(t *testing.T) {
		b := okGet(t, s, "/api/v1/players/S01?as_of_day=21")
		eq(t, "days_observed", b["days_observed"], 20.0)
		eq(t, "last_active_day", b["last_active_day"], 20.0)
		eq(t, "sessions_to_date", b["sessions_to_date"], 3.0)
		eq(t, "deposits_to_date", b["deposits_to_date"], 6.0)
		eq(t, "deposits_eur_to_date", b["deposits_eur_to_date"], 600.0)
		near(t, "score", b["score"], 0.95)
		eq(t, "rank", b["rank"], 1.0)
		eq(t, "band", b["band"], "high")
		eq(t, "rank_of", b["rank_of"], 10.0)
		eq(t, "first_high_day", b["first_high_day"], 14.0)
		eq(t, "first_rule_flag_day", b["first_rule_flag_day"], 14.0)
		reasons, _ := b["reasons"].([]any)
		if len(reasons) != 1 || reasons[0].(map[string]any)["text"] != "R21" {
			t.Errorf("reasons = %v", b["reasons"])
		}
		flags, _ := b["rule_flags"].([]any)
		if len(flags) != 1 {
			t.Fatalf("rule_flags = %v", b["rule_flags"])
		}
		f := flags[0].(map[string]any)
		eq(t, "flag rule_id", f["rule_id"], "R_DEP_2000_30D")
		eq(t, "flag text", f["text"], "Deposits over 2,000 € in 30 days")
		eq(t, "flag first_day", f["first_day"], 14.0)
		if _, ok := b["meta"].(map[string]any); !ok {
			t.Errorf("meta = %v", b["meta"])
		}
	})

	t.Run("TestPlayer_FlagOnCutoffIncluded", func(t *testing.T) {
		b := okGet(t, s, "/api/v1/players/S02?as_of_day=21")
		eq(t, "first_rule_flag_day", b["first_rule_flag_day"], 21.0)
		eq(t, "last_active_day", b["last_active_day"], nil)
	})

	t.Run("TestPlayer_CutOff", func(t *testing.T) {
		raw, _ := json.Marshal(okGet(t, s, "/api/v1/players/S01?as_of_day=21"))
		for _, bad := range []string{"0.999", "AFTER-CUTOFF", "9999", "R_OTHER", "OTHER-RULE-TEXT"} {
			if strings.Contains(string(raw), bad) {
				t.Errorf("response leaks %q: %s", bad, raw)
			}
		}
	})

	t.Run("TestPlayer_CutoffDayExcluded", func(t *testing.T) {
		b := okGet(t, s, "/api/v1/players/S01?as_of_day=14")
		eq(t, "sessions at 14", b["sessions_to_date"], 1.0)
		eq(t, "last_active_day at 14", b["last_active_day"], 5.0)
		eq(t, "sessions at 21", okGet(t, s, "/api/v1/players/S01?as_of_day=21")["sessions_to_date"], 3.0)
	})

	t.Run("TestPlayer_NotInQueue", func(t *testing.T) {
		b := rawKeys(t, s, "/api/v1/players/S99?as_of_day=21")
		wantKeys(t, b, false, "score", "band", "rank", "rank_of", "reasons")
		for k, want := range map[string]string{
			"days_observed": "21", "last_active_day": "3", "sessions_to_date": "0",
			"first_high_day": "7", "first_rule_flag_day": "7",
		} {
			eq(t, k, string(b[k]), want)
		}
		wantKeys(t, b, true, "rule_flags", "deposits_eur_to_date")
	})

	t.Run("TestPlayer_BeforeFirstActivity", func(t *testing.T) {
		for _, mode := range []string{"normal", "blind"} {
			for _, path := range []string{"", "/timeline", "/reviews"} {
				url := "/api/v1/players/S80" + path + "?as_of_day=14&mode=" + mode
				if rec, body := send(t, s, http.MethodGet, url, "", reviewerA); rec.Code != 404 || body["code"] != "not_found" {
					t.Errorf("%s = %d %v", url, rec.Code, body)
				}
			}
			if rec, body := post(t, s, "S80", reviewBody(14, "no_concern", "", mode)); rec.Code != 404 || body["code"] != "not_found" {
				t.Errorf("post %s = %d %v", mode, rec.Code, body)
			}
		}
		okGet(t, s, "/api/v1/players/S80?as_of_day=21")
	})

	t.Run("TestTimeline", func(t *testing.T) {
		b := okGet(t, s, "/api/v1/players/S01/timeline?as_of_day=21")
		days, _ := b["days"].([]any)
		if len(days) != 3 {
			t.Fatalf("days = %v", b["days"])
		}
		for i, w := range []struct{ day, dep, eur, play float64 }{{5, 1, 100, 30.5}, {14, 2, 200, 45}, {20, 3, 300, 90.25}} {
			d := days[i].(map[string]any)
			eq(t, "day", d["day"], w.day)
			eq(t, "deposits_n", d["deposits_n"], w.dep)
			eq(t, "deposits_eur", d["deposits_eur"], w.eur)
			near(t, "play_minutes", d["play_minutes"], w.play)
		}
		scores, _ := b["scores"].([]any)
		if len(scores) != 3 {
			t.Fatalf("scores = %v", b["scores"])
		}
		for i, w := range []struct {
			day, score float64
			band       string
		}{{7, 0.10, "low"}, {14, 0.95, "high"}, {21, 0.95, "high"}} {
			x := scores[i].(map[string]any)
			eq(t, "day", x["day"], w.day)
			near(t, "score", x["score"], w.score)
			eq(t, "band", x["band"], w.band)
		}
		eq(t, "end_balance_eur", days[0].(map[string]any)["end_balance_eur"], 250.0)
		eq(t, "no end_balance_eur", days[1].(map[string]any)["end_balance_eur"], nil)
		eq(t, "chase", days[2].(map[string]any)["chase_sessions_n"], 1.0)
		eq(t, "first_high_day", b["first_high_day"], 14.0)
		eq(t, "first_rule_flag_day", b["first_rule_flag_day"], 14.0)
	})

	t.Run("TestTimeline_ScoresHaveGaps", func(t *testing.T) {
		scores, _ := okGet(t, s, "/api/v1/players/S98/timeline?as_of_day=28")["scores"].([]any)
		if len(scores) != 2 || scores[0].(map[string]any)["day"] != 7.0 || scores[1].(map[string]any)["day"] != 21.0 {
			t.Fatalf("scores = %v, want days 7 and 21", scores)
		}
	})
}

func TestPlayer_NoRanks(t *testing.T) {
	f := playerFixture()
	f.SkipRanks = true
	s := serve(t, f)
	for _, path := range []string{"/api/v1/players/S01", "/api/v1/players/S01/timeline"} {
		if rec, body := get(t, s, path); rec.Code != 404 || body["code"] != "no_ranks" {
			t.Errorf("%s = %d %v", path, rec.Code, body)
		}
	}
}

func TestPlayer_Errors(t *testing.T) {
	rec, body := get(t, serve(t, nil), "/api/v1/players/S01")
	eq(t, "no model code", rec.Code, 404)
	eq(t, "no model body", body["code"], "no_active_model")
	s := serve(t, playerFixture())
	for _, c := range []struct {
		path string
		code int
		body string
	}{
		{"/api/v1/players/S77", 404, "not_found"},
		{"/api/v1/players/S01?as_of_day=99", 400, "bad_request"},
		{"/api/v1/players/S01?as_of_day=8", 400, "bad_request"},
		{"/api/v1/players/S01?mode=blnd", 400, "bad_request"},
		{"/api/v1/players/S77/timeline", 404, "not_found"},
		{"/api/v1/players/S01/timeline?as_of_day=-7", 400, "bad_request"},
		{"/api/v1/players/S01/timeline?as_of_day=14&mode=x", 400, "bad_request"},
	} {
		rec, body := get(t, s, c.path)
		if rec.Code != c.code || body["code"] != c.body {
			t.Errorf("%s = %d %v, want %d %s", c.path, rec.Code, body, c.code, c.body)
		}
	}
}

func rawKeys(t *testing.T, s *apihttp.Server, path string) map[string]json.RawMessage {
	t.Helper()
	rec, _ := get(t, s, path)
	if rec.Code != 200 {
		t.Fatalf("%s: code = %d %s", path, rec.Code, rec.Body)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func wantKeys(t *testing.T, m map[string]json.RawMessage, present bool, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if _, ok := m[k]; ok != present {
			t.Errorf("key %q present = %v, want %v", k, ok, present)
		}
	}
}

func TestPlayer_Blind(t *testing.T) {
	s := serve(t, playerFixture())
	b := rawKeys(t, s, "/api/v1/players/S01?as_of_day=21&mode=blind")
	wantKeys(t, b, false, "score", "band", "rank", "rank_of", "first_high_day", "first_rule_flag_day", "reasons", "rule_flags")
	wantKeys(t, b, true, "player_id", "operator_code", "as_of_day", "days_observed", "last_active_day", "sessions_to_date", "deposits_to_date", "meta")
	n := rawKeys(t, s, "/api/v1/players/S01?as_of_day=21")
	wantKeys(t, n, true, "score", "band", "reasons")
}

func TestTimeline_Blind(t *testing.T) {
	s := serve(t, playerFixture())
	b := rawKeys(t, s, "/api/v1/players/S01/timeline?as_of_day=21&mode=blind")
	n := rawKeys(t, s, "/api/v1/players/S01/timeline?as_of_day=21")
	wantKeys(t, b, true, "days")
	wantKeys(t, b, false, "scores", "first_high_day", "first_rule_flag_day")
	wantKeys(t, n, true, "scores")
	if string(b["days"]) != string(n["days"]) {
		t.Errorf("blind days = %s, want %s", b["days"], n["days"])
	}
}

func TestTimeline_BlindNoActivity(t *testing.T) {
	s := serve(t, playerFixture())
	b := rawKeys(t, s, "/api/v1/players/S02/timeline?as_of_day=21&mode=blind")
	eq(t, "days", string(b["days"]), "[]")
	wantKeys(t, b, false, "scores")
}
