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
	f.Sample = []fxSample{
		{"A01", "model", 0, 14}, {"A03", "rules", 1, 21}, {"B05", "both", 2, 14}, {"SY", "model", 3, 21}, {"SZ", "rules", 4, 28},
	}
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
	eq(t, "ids", strings.Join(got, ","), "A01,A03,B05,SY,SZ")
	eq(t, "item keys in and outside the queue", keySet(body.Items[3]), keySet(body.Items[0]))
	for i, want := range []string{"14", "21", "14", "21", "28"} {
		eq(t, "as_of_day of "+got[i], string(body.Items[i]["as_of_day"]), want)
	}
	eq(t, "days_observed at the case's own week", string(body.Items[0]["days_observed"]), "14")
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
		eq(t, "own week of "+path, string(in["as_of_day"]), "14")
	}
}

func TestBlindCase_UsesItsOwnWeek(t *testing.T) {
	f := blindFixture()
	f.Players[0].Activity = []fxActivity{{Day: 13, DepositsN: 1}, {Day: 14, DepositsN: 9}, {Day: 20, DepositsN: 9}}
	f.Players[0].Sessions = []fxSession{{SessionNo: 1, Day: 13, DepositsN: 1}, {SessionNo: 2, Day: 14, DepositsN: 9}}
	s := serve(t, f)
	for _, day := range []string{"7", "14", "21"} {
		q := "?as_of_day=" + day + "&mode=blind"
		p := blindGet(t, s, "/api/v1/players/A01"+q, reviewerA)
		eq(t, "as_of_day asked "+day, p["as_of_day"], 14.0)
		eq(t, "deposits_to_date asked "+day, p["deposits_to_date"], 1.0)
		eq(t, "last_active_day asked "+day, p["last_active_day"], 13.0)
		days := blindGet(t, s, "/api/v1/players/A01/timeline"+q, reviewerA)["days"].([]any)
		if len(days) != 1 || days[0].(map[string]any)["day"] != 13.0 {
			t.Errorf("timeline asked %s = %v, want day 13 only", day, days)
		}
		eq(t, "queue last_active_day asked "+day, itemsOf(t, blindGet(t, s, "/api/v1/queue"+q, reviewerA))[0]["last_active_day"], 13.0)
	}
}

func TestBlindCase_OutsideTheSample(t *testing.T) {
	s := serve(t, blindFixture())
	for _, path := range []string{"", "/timeline", "/reviews"} {
		if rec, b := send(t, s, http.MethodGet, "/api/v1/players/A02"+path+"?as_of_day=14&mode=blind", "", reviewerA); rec.Code != 404 || b["code"] != "not_found" {
			t.Errorf("%q = %d %v", path, rec.Code, b)
		}
	}
	if rec, b := post(t, s, "A02", reviewBody(14, "no_concern", "", "blind")); rec.Code != 404 || b["code"] != "not_found" {
		t.Errorf("post = %d %v", rec.Code, b)
	}
}

func TestBlindReview_OnlyAtItsOwnWeek(t *testing.T) {
	s := serve(t, blindFixture())
	if rec, b := post(t, s, "A01", reviewBody(21, "no_concern", "", "blind")); rec.Code != 422 || b["code"] != "invalid" {
		t.Errorf("another week = %d %v", rec.Code, b)
	}
	if rec, b := post(t, s, "A01", reviewBody(14, "no_concern", "", "blind")); rec.Code != 201 {
		t.Errorf("own week = %d %v", rec.Code, b)
	}
}

func TestBlindQueue_IgnoresBand(t *testing.T) {
	s := serve(t, blindFixture())
	items := itemsOf(t, blindGet(t, s, "/api/v1/queue?as_of_day=21&mode=blind&band=low", reviewerA))
	eq(t, "ids", ids(items), "A01,A03,B05,SY,SZ")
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
		"A01:reviewed:no_concern,A03:pending:,B05:pending:,SY:pending:,SZ:pending:")
	eq(t, "reviewed", ids(itemsOf(t, blindGet(t, s, base+"&review_status=reviewed", reviewerA))), "A01")
	eq(t, "pending", ids(itemsOf(t, blindGet(t, s, base+"&review_status=pending", reviewerA))), "A03,B05,SY,SZ")
	d7 := itemsOf(t, blindGet(t, s, "/api/v1/queue?as_of_day=7&mode=blind", reviewerA))
	eq(t, "any selected week", d7[0]["review_status"], "reviewed")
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
	eq(t, "as_of_day=7", n("/api/v1/players/A01/reviews?as_of_day=7&mode=blind", reviewerA), 1)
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
