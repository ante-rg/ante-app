package http_test

import "testing"

func players() []fxPlayer {
	var ps []fxPlayer
	for _, p := range []struct{ id, op string }{{"p1", "P1"}, {"p2", "P1"}, {"p3", "P2"}} {
		ps = append(ps, fxPlayer{ID: p.id, Operator: p.op, LastDay: 21, Scores: map[int32]float64{7: 0.5, 14: 0.5, 21: 0.5}})
	}
	return ps
}

func replayWithCard(t *testing.T, card string) map[string]any {
	t.Helper()
	rec, body := get(t, serve(t, &fixture{Card: card, Players: players()}), "/api/v1/replay")
	if rec.Code != 200 {
		t.Fatalf("code = %d %v", rec.Code, body)
	}
	return body
}

func TestReplay_NoActiveModel(t *testing.T) {
	rec, body := get(t, serve(t, nil), "/api/v1/replay")
	if rec.Code != 404 || body["code"] != "no_active_model" {
		t.Fatalf("got %d %v", rec.Code, body)
	}
}

func TestReplay_NoRanks(t *testing.T) {
	rec, body := get(t, serve(t, &fixture{SkipRanks: true, Players: players()}), "/api/v1/replay")
	if rec.Code != 404 || body["code"] != "no_ranks" {
		t.Fatalf("got %d %v", rec.Code, body)
	}
}

func TestReplay_OK(t *testing.T) {
	body := replayWithCard(t, `{"model_version":"test-v0","day_zero":"2024-01-01","default_day":14}`)
	meta, _ := body["meta"].(map[string]any)
	want := map[string]any{"day_zero": "2024-01-01", "min_day": 7.0, "max_day": 21.0, "default_day": 14.0, "model_version": "test-v0"}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("%s = %v, want %v", k, body[k], v)
		}
	}
	if _, ok := meta["capacity"]; ok || meta["dataset_version"] != nil || meta["feature_set_version"] != nil || meta["model_version"] != "test-v0" {
		t.Errorf("meta = %v", meta)
	}
}

func TestReplay_DefaultDayClamped(t *testing.T) {
	if got := replayWithCard(t, `{"day_zero":"2024-01-01","default_day":999}`)["default_day"]; got != 21.0 {
		t.Fatalf("default_day = %v", got)
	}
}

func TestReplay_CardVersions(t *testing.T) {
	body := replayWithCard(t, `{"day_zero":"2024-01-01","dataset_version":"tsi-100-v1","feature_set_version":"f1"}`)
	meta, _ := body["meta"].(map[string]any)
	if meta["dataset_version"] != "tsi-100-v1" || meta["feature_set_version"] != "f1" {
		t.Fatalf("meta = %v", meta)
	}
}
