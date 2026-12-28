package http_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	apihttp "github.com/ante-rg/ante-app/api/internal/http"
)

func brand(prefix, operator string, n int, top float64, weeks ...int32) []fxPlayer {
	ps := make([]fxPlayer, n)
	for i := range ps {
		ps[i] = fxPlayer{
			ID: fmt.Sprintf("%s%02d", prefix, i+1), Operator: operator, LastDay: 200,
			Scores: map[int32]float64{}, Reasons: map[int32]string{},
		}
		for _, w := range weeks {
			ps[i].Scores[w] = top - 0.01*float64(i)
		}
	}
	return ps
}

func queueFixture() *fixture {
	ps := append(brand("A", "P1", 30, 0.9, 7, 14, 21), brand("B", "P2", 10, 0.8, 7, 14, 21)...)
	return &fixture{Players: ps}
}

func queue(t *testing.T, s *apihttp.Server, query string) map[string]any {
	t.Helper()
	rec, body := get(t, s, "/api/v1/queue?"+query)
	if rec.Code != 200 {
		t.Fatalf("code = %d %v", rec.Code, body)
	}
	return body
}

func itemsOf(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	raw, ok := body["items"].([]any)
	if !ok {
		t.Fatalf("items not an array: %v", body["items"])
	}
	out := make([]map[string]any, len(raw))
	for i, r := range raw {
		out[i] = r.(map[string]any)
	}
	return out
}

func ids(items []map[string]any) string {
	var s []string
	for _, it := range items {
		s = append(s, it["player_id"].(string))
	}
	return strings.Join(s, ",")
}

const allBands = "&band=high,elevated,low"

func byID(items []map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, it := range items {
		out[it["player_id"].(string)] = it
	}
	return out
}

func TestQueue_PerBrandRank(t *testing.T) {
	f := queueFixture()
	f.Players[0].Reasons[14] = `[{"code":"b","text":"TOP","weight":0.7},{"code":"a","text":"minor","weight":0.2}]`
	f.Players[0].Flags = []int32{7}
	f.Players[1].FirstDay = 3
	f.Players[1].Activity = []fxActivity{{Day: 5}}
	f.Players[1].Flags = []int32{14}
	s := serve(t, f)

	body := queue(t, s, "as_of_day=14")
	items := itemsOf(t, body)
	eq(t, "default is high only", ids(items), "A01,A02,B01")
	for i, w := range []struct{ rank, of float64 }{{1, 30}, {2, 30}, {1, 10}} {
		eq(t, "band", items[i]["band"], "high")
		eq(t, "rank", items[i]["rank"], w.rank)
		eq(t, "rank_of", items[i]["rank_of"], w.of)
		eq(t, "review_status", items[i]["review_status"], "pending")
		eq(t, "last_outcome", items[i]["last_outcome"], nil)
		eq(t, "trend length", len(items[i]["score_trend"].([]any)), 12)
	}
	near(t, "score", items[0]["score"], 0.9)
	eq(t, "main_reason", items[0]["main_reason"], "TOP")
	eq(t, "days_observed", items[0]["days_observed"], 14.0)
	eq(t, "last_active_day without activity", items[0]["last_active_day"], nil)
	eq(t, "days_observed from first_day", items[1]["days_observed"], 11.0)
	eq(t, "last_active_day", items[1]["last_active_day"], 5.0)
	eq(t, "A01 flagged in an earlier week only", items[0]["flagged_by_rules"], false)
	eq(t, "A02 flagged", items[1]["flagged_by_rules"], true)
	counts := body["counts"].(map[string]any)
	for k, v := range map[string]float64{"high": 3, "elevated": 5, "low": 32, "pending_review": 8, "new_high_since_previous_week": 0} {
		eq(t, k, counts[k], v)
	}

	all := itemsOf(t, queue(t, s, "as_of_day=14"+allBands))
	eq(t, "rows", len(all), 40)
	eq(t, "order by rank / rank_of", ids(all[:8]), "A01,A02,A03,B01,A04,A05,A06,B02")
	eq(t, "operator filter", ids(itemsOf(t, queue(t, s, "as_of_day=14&operator=P2"))), "B01")
}

func TestQueue_NoFutureData(t *testing.T) {
	base := func() *fixture {
		ps := brand("A", "P1", 10, 0.9, 14)
		ps[0].Activity = []fxActivity{{Day: 13, DepositsN: 1}}
		ps[0].Reasons[14] = `[{"code":"c","text":"NOW","weight":0.5}]`
		return &fixture{Players: ps}
	}
	later := base()
	p := &later.Players[0]
	p.Activity = append(p.Activity, fxActivity{Day: 14, DepositsN: 9}, fxActivity{Day: 20, DepositsN: 9})
	p.Sessions = []fxSession{{SessionNo: 1, Day: 14}, {SessionNo: 2, Day: 20}}
	p.Flags = []int32{15}
	p.Scores[21] = 0.999
	p.Reasons[21] = `[{"code":"x","text":"AFTER-CUTOFF","weight":0.9}]`

	want := queue(t, serve(t, base()), "as_of_day=14"+allBands)
	got := queue(t, serve(t, later), "as_of_day=14"+allBands)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	eq(t, "last_active_day", itemsOf(t, got)[0]["last_active_day"], 13.0)
}

func TestQueue_Trend(t *testing.T) {
	ps := brand("A", "P1", 10, 0.5, 98)
	for week, score := range map[int32]float64{14: 0.77, 21: 0.3, 35: 0.4, 105: 0.999} {
		ps[0].Scores[week] = score
	}
	trend := itemsOf(t, queue(t, serve(t, &fixture{Players: ps}), "as_of_day=98"))[0]["score_trend"].([]any)
	if len(trend) != 12 {
		t.Fatalf("len = %d", len(trend))
	}
	want := map[int]float64{0: 0.3, 2: 0.4, 11: 0.5}
	for i, v := range trend {
		if w, ok := want[i]; ok {
			near(t, fmt.Sprintf("trend[%d]", i), v, w)
		} else if v != nil {
			t.Errorf("trend[%d] = %v, want null", i, v)
		}
	}
}

func TestQueue_NewHighSincePreviousWeek(t *testing.T) {
	ps := brand("A", "P1", 10, 0.5, 7, 14, 21)
	ps[1].Scores[21] = 0.9
	s := serve(t, &fixture{Players: ps})
	for day, want := range map[int]float64{7: 1, 14: 0, 21: 1} {
		counts := queue(t, s, fmt.Sprintf("as_of_day=%d", day))["counts"].(map[string]any)
		eq(t, fmt.Sprintf("day %d", day), counts["new_high_since_previous_week"], want)
	}
}

func TestQueue_EmptyWeek(t *testing.T) {
	body := queue(t, serve(t, &fixture{Players: brand("A", "P1", 3, 0.5, 7, 21)}), "as_of_day=14")
	if items, ok := body["items"].([]any); !ok || len(items) != 0 {
		t.Fatalf("items = %v", body["items"])
	}
	counts := body["counts"].(map[string]any)
	for _, k := range []string{"high", "elevated", "low", "pending_review", "new_high_since_previous_week"} {
		eq(t, k, counts[k], 0.0)
	}
}

func TestQueue_Errors(t *testing.T) {
	s := serve(t, queueFixture())
	for _, query := range []string{
		"as_of_day=-7", "as_of_day=0", "as_of_day=15", "as_of_day=28",
		"band=foo", "band=high,foo", "band=insufficient_data", "mode=blnd", "review_status=foo",
	} {
		if rec, body := get(t, s, "/api/v1/queue?"+query); rec.Code != 400 {
			t.Errorf("%s: %d %v, want 400", query, rec.Code, body)
		}
	}
}

func TestQueue_NoActiveModel(t *testing.T) {
	if rec, body := get(t, serve(t, nil), "/api/v1/queue"); rec.Code != 404 || body["code"] != "no_active_model" {
		t.Fatalf("no model: %d %v", rec.Code, body)
	}
}

func TestQueue_NoRanks(t *testing.T) {
	s := serve(t, &fixture{SkipRanks: true, Players: players()})
	if rec, body := get(t, s, "/api/v1/queue"); rec.Code != 404 || body["code"] != "no_ranks" {
		t.Fatalf("no ranks: %d %v", rec.Code, body)
	}
}

func TestQueue_Reviews(t *testing.T) {
	s := serve(t, queueFixture())
	save := func(player string, day int, outcome string) {
		t.Helper()
		if rec, b := post(t, s, player, reviewBody(day, outcome, "", "normal")); rec.Code != 201 {
			t.Fatalf("save %s: %d %v", player, rec.Code, b)
		}
	}
	pending := func(day int) any {
		t.Helper()
		return queue(t, s, fmt.Sprintf("as_of_day=%d", day))["counts"].(map[string]any)["pending_review"]
	}
	save("A02", 14, "no_concern")
	save("A02", 14, "intervention_needed")
	save("A05", 21, "not_enough_data")

	t.Run("status and last outcome respect the day", func(t *testing.T) {
		items := byID(itemsOf(t, queue(t, s, "as_of_day=14"+allBands)))
		if it := items["A02"]; it["review_status"] != "reviewed" || it["last_outcome"] != "intervention_needed" {
			t.Fatalf("A02 = %v", it)
		}
		if it := items["A05"]; it["review_status"] != "pending" || it["last_outcome"] != nil {
			t.Fatalf("A05 = %v", it)
		}
	})
	t.Run("reviewed filter keeps rank order and ranks", func(t *testing.T) {
		items := itemsOf(t, queue(t, s, "as_of_day=21&review_status=reviewed"+allBands))
		if ids(items) != "A05" || items[0]["rank"] != 5.0 {
			t.Fatalf("items = %v", items)
		}
	})
	t.Run("pending filter drops reviewed players", func(t *testing.T) {
		items := itemsOf(t, queue(t, s, "as_of_day=21&review_status=pending"+allBands))
		if len(items) != 39 || items[0]["player_id"] != "A01" || items[1]["player_id"] != "A02" {
			t.Fatalf("ids = %s", ids(items))
		}
	})
	t.Run("pending count", func(t *testing.T) {
		eq(t, "day 21", pending(21), 7.0)
		eq(t, "day 14", pending(14), 7.0)
		eq(t, "day 7", pending(7), 8.0)
	})
	t.Run("an earlier week's review does not count", func(t *testing.T) {
		it := byID(itemsOf(t, queue(t, s, "as_of_day=21"+allBands)))["A02"]
		if it["review_status"] != "pending" || it["last_outcome"] != nil {
			t.Fatalf("A02 = %v", it)
		}
	})
	t.Run("all equals no parameter", func(t *testing.T) {
		a := itemsOf(t, queue(t, s, "as_of_day=14&review_status=all"))
		b := itemsOf(t, queue(t, s, "as_of_day=14"))
		eq(t, "ids", ids(a), ids(b))
	})
}
