package http_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	apihttp "github.com/ante-rg/ante-app/api/internal/http"
)

const (
	reviewerA = "a@example.com"
	reviewerB = "b@example.com"
)

func blindFixture() *fixture {
	f := queueFixture()
	f.Players[0].Flags = []int32{7}
	f.Players[0].Activity = []fxActivity{{Day: 5}}
	f.Players = append(f.Players,
		fxPlayer{ID: "SY", Operator: "P1", LastDay: 30, Activity: []fxActivity{{Day: 5}}},
		fxPlayer{ID: "SZ", Operator: "P1", FirstDay: 21, LastDay: 30},
	)
	f.Sample = []fxSample{{"A01", "model", 0}, {"A03", "rules", 1}, {"B05", "both", 2}, {"SY", "model", 3}, {"SZ", "rules", 4}}
	return f
}

func blindGet(t *testing.T, s *apihttp.Server, path, email string) map[string]any {
	t.Helper()
	rec, body := send(t, s, http.MethodGet, path, "", email)
	if rec.Code != 200 {
		t.Fatalf("%s: code = %d %s", path, rec.Code, rec.Body)
	}
	return body
}

func statuses(items []map[string]any) string {
	var out []string
	for _, it := range items {
		o, _ := it["last_outcome"].(string)
		out = append(out, it["player_id"].(string)+":"+it["review_status"].(string)+":"+o)
	}
	return strings.Join(out, ",")
}

func seedBlindReviews(t *testing.T, s *apihttp.Server) {
	t.Helper()
	for _, c := range []struct{ email, player, mode string }{
		{reviewerA, "A01", "blind"}, {reviewerA, "A03", "normal"}, {reviewerB, "B05", "blind"},
	} {
		path := "/api/v1/players/" + c.player + "/reviews"
		if rec, b := send(t, s, http.MethodPost, path, reviewBody(14, "no_concern", "", c.mode), c.email); rec.Code != 201 {
			t.Fatalf("post %s: %d %v", c.player, rec.Code, b)
		}
	}
}

func keySet(m map[string]json.RawMessage) string {
	return strings.Join(slices.Sorted(maps.Keys(m)), ",")
}

var blindHidden = []string{
	"score", "band", "rank", "rank_of", "reasons", "score_trend", "main_reason", "flagged_by_rules",
	"first_high_day", "first_rule_flag_day", "rule_flags", "source", "position",
}

func TestBlindQueue_OrderAndFields(t *testing.T) {
	s := serve(t, blindFixture())
	rec, _ := send(t, s, http.MethodGet, "/api/v1/queue?as_of_day=21&mode=blind", "", reviewerA)
	var body struct {
		Mode   string                       `json:"mode"`
		Counts json.RawMessage              `json:"counts"`
		Items  []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	eq(t, "mode", body.Mode, "blind")
	eq(t, "counts", string(body.Counts), "{}")
	var got []string
	for _, it := range body.Items {
		got = append(got, strings.Trim(string(it["player_id"]), `"`))
		wantKeys(t, it, false, blindHidden...)
	}
	eq(t, "ids", strings.Join(got, ","), "A01,A03,B05,SY")
	eq(t, "item keys in and outside the queue", keySet(body.Items[3]), keySet(body.Items[0]))
	eq(t, "days_observed", string(body.Items[3]["days_observed"]), "21")
	eq(t, "last_active_day", string(body.Items[3]["last_active_day"]), "5")
}

func TestBlindPlayer_SameKeysInAndOutsideQueue(t *testing.T) {
	s := serve(t, blindFixture())
	for _, path := range []string{"", "/timeline"} {
		in := rawKeys(t, s, "/api/v1/players/A01"+path+"?as_of_day=21&mode=blind")
		out := rawKeys(t, s, "/api/v1/players/SY"+path+"?as_of_day=21&mode=blind")
		wantKeys(t, in, false, append([]string{"scores"}, blindHidden...)...)
		eq(t, "keys of "+path, keySet(out), keySet(in))
	}
}

func TestBlindQueue_IgnoresBand(t *testing.T) {
	s := serve(t, blindFixture())
	items := itemsOf(t, blindGet(t, s, "/api/v1/queue?as_of_day=21&mode=blind&band=low", reviewerA))
	eq(t, "ids", ids(items), "A01,A03,B05,SY")
}

func TestBlindQueue_OperatorFilter(t *testing.T) {
	s := serve(t, blindFixture())
	eq(t, "P2", ids(itemsOf(t, blindGet(t, s, "/api/v1/queue?as_of_day=21&mode=blind&operator=P2", reviewerA))), "B05")
	body := blindGet(t, s, "/api/v1/queue?as_of_day=21&mode=blind&operator=P9", reviewerA)
	if items, ok := body["items"].([]any); !ok || len(items) != 0 {
		t.Fatalf("items = %v", body["items"])
	}
}

func TestBlindQueue_OwnBlindReviewsOnly(t *testing.T) {
	s := serve(t, blindFixture())
	seedBlindReviews(t, s)
	base := "/api/v1/queue?as_of_day=21&mode=blind"
	eq(t, "a", statuses(itemsOf(t, blindGet(t, s, base, reviewerA))),
		"A01:reviewed:no_concern,A03:pending:,B05:pending:,SY:pending:")
	eq(t, "reviewed", ids(itemsOf(t, blindGet(t, s, base+"&review_status=reviewed", reviewerA))), "A01")
	eq(t, "pending", ids(itemsOf(t, blindGet(t, s, base+"&review_status=pending", reviewerA))), "A03,B05,SY")
	d7 := itemsOf(t, blindGet(t, s, "/api/v1/queue?as_of_day=7&mode=blind", reviewerA))
	eq(t, "day 7", d7[0]["review_status"], "pending")
	for day, want := range map[string]string{"14": "reviewed", "21": "pending"} {
		normal := byID(itemsOf(t, blindGet(t, s, "/api/v1/queue?as_of_day="+day+allBands, reviewerA)))
		for _, id := range []string{"A01", "A03", "B05"} {
			eq(t, id+" at "+day, normal[id]["review_status"], want)
		}
	}
}

func TestBlindReviews_OwnOnly(t *testing.T) {
	s := serve(t, blindFixture())
	seedBlindReviews(t, s)
	n := func(path, email string) int {
		return len(blindGet(t, s, path, email)["items"].([]any))
	}
	const day = "?as_of_day=21"
	for _, c := range []struct {
		name, path, email string
		want              int
	}{
		{"a blind A01", "A01/reviews" + day + "&mode=blind", reviewerA, 1},
		{"b blind A01", "A01/reviews" + day + "&mode=blind", reviewerB, 0},
		{"a blind A03", "A03/reviews" + day + "&mode=blind", reviewerA, 0},
		{"a normal A03", "A03/reviews" + day, reviewerA, 1},
	} {
		if got := n("/api/v1/players/"+c.path, c.email); got != c.want {
			t.Errorf("%s: %d items, want %d", c.name, got, c.want)
		}
	}
	eq(t, "as_of_day=7", n("/api/v1/players/A01/reviews?as_of_day=7&mode=blind", reviewerA), 0)
	eq(t, "as_of_day=14", n("/api/v1/players/A01/reviews?as_of_day=14&mode=blind", reviewerA), 1)
	if rec, _ := send(t, s, http.MethodGet, "/api/v1/players/A01/reviews"+day+"&mode=x", "", reviewerA); rec.Code != 400 {
		t.Errorf("bad mode code = %d", rec.Code)
	}
}

func TestBlindQueue_NoSample(t *testing.T) {
	s := serve(t, queueFixture())
	body := blindGet(t, s, "/api/v1/queue?as_of_day=21&mode=blind", reviewerA)
	if items, ok := body["items"].([]any); !ok || len(items) != 0 {
		t.Fatalf("items = %v", body["items"])
	}
}
