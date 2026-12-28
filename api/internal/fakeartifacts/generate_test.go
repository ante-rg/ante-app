package fakeartifacts

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

const testRuleID = "R_DEP_2000_30D"

func sumWindow(x []float64, cutoff, w int32) float64 {
	var s float64
	for d := max(0, cutoff-w); d < min(cutoff, int32(len(x))); d++ {
		s += x[d]
	}
	return s
}

func firstFlagDays(ds Dataset) map[string]int32 {
	m := map[string]int32{}
	for _, f := range ds.RuleFlags {
		if _, ok := m[f.PlayerID]; !ok {
			m[f.PlayerID] = f.Day
		}
	}
	return m
}

func TestGenerate_Deterministic(t *testing.T) {
	if !reflect.DeepEqual(Generate(1), Generate(1)) {
		t.Fatal("same seed gave different datasets")
	}
	if reflect.DeepEqual(Generate(2), Generate(1)) {
		t.Fatal("different seeds gave equal datasets")
	}
}

func TestGenerate_Invariants(t *testing.T) {
	ds := Generate(1)
	checkPlayers(t, ds)
	checkSessions(t, ds)
	checkActivity(t, ds)
	checkScores(t, ds)
	checkScoreValues(t, ds)
	checkActivityValues(t, ds)
	checkSampleContent(t, ds)
	checkRuleFlags(t, ds)
	checkSample(t, ds)
	if ds.DefaultDay != 119 || ds.DayZero != "2024-01-01" {
		t.Errorf("DefaultDay, DayZero = %d, %q, want 119, 2024-01-01", ds.DefaultDay, ds.DayZero)
	}
}

func checkPlayers(t *testing.T, ds Dataset) {
	t.Helper()
	if len(ds.Players) != 100 {
		t.Fatalf("players = %d, want 100", len(ds.Players))
	}
	esc := 0
	for i, p := range ds.Players {
		if want := fmt.Sprintf("S%03d", i+1); p.ID != want {
			t.Errorf("player %d ID = %s, want %s", i, p.ID, want)
		}
		if want := fmt.Sprintf("P%d", i/20+1); p.Operator != want {
			t.Errorf("%s operator = %s, want %s", p.ID, p.Operator, want)
		}
		if p.FirstDay < 0 || p.FirstDay > 56 {
			t.Errorf("%s FirstDay = %d out of [0,56]", p.ID, p.FirstDay)
		}
		if n := p.LastDay - p.FirstDay; n < 50 || n > 700 {
			t.Errorf("%s history = %d days, out of [50,700]", p.ID, n)
		}
		if p.Escalating {
			esc++
		}
	}
	if esc != 15 {
		t.Errorf("escalating = %d, want 15", esc)
	}
}

func checkSessions(t *testing.T, ds Dataset) {
	t.Helper()
	next := map[string]int32{}
	for _, s := range ds.Sessions {
		next[s.PlayerID]++
		if s.No != next[s.PlayerID] {
			t.Fatalf("%s session No = %d, want %d", s.PlayerID, s.No, next[s.PlayerID])
		}
		if want := s.DurationS >= 7200 && s.DepositsN >= 3 && s.NetResultEUR < 0; s.IsChase != want {
			t.Fatalf("%s #%d IsChase = %v, want %v", s.PlayerID, s.No, s.IsChase, want)
		}
	}
	for _, p := range ds.Players {
		if next[p.ID] != p.SessionCount {
			t.Errorf("%s sessions = %d, SessionCount = %d", p.ID, next[p.ID], p.SessionCount)
		}
	}
}

func checkActivity(t *testing.T, ds Dataset) {
	t.Helper()
	span := map[string]Player{}
	for _, p := range ds.Players {
		span[p.ID] = p
	}
	sess, dep := map[string]int32{}, map[string]int32{}
	for _, a := range ds.Activity {
		if a.Day < span[a.PlayerID].FirstDay || a.Day > span[a.PlayerID].LastDay {
			t.Fatalf("%s activity day %d out of range", a.PlayerID, a.Day)
		}
		sess[a.PlayerID] += a.SessionsN
		dep[a.PlayerID] += a.DepositsN
	}
	for _, p := range ds.Players {
		if sess[p.ID] != p.SessionCount || dep[p.ID] != p.DepositCount {
			t.Errorf("%s activity sums (%d,%d) != players (%d,%d)",
				p.ID, sess[p.ID], dep[p.ID], p.SessionCount, p.DepositCount)
		}
	}
}

func checkScores(t *testing.T, ds Dataset) {
	t.Helper()
	ser := recompute(ds)
	i := 0
	for _, p := range ds.Players {
		var want []int32
		for c := int32(7); c <= p.LastDay+7; c += 7 {
			if slices.ContainsFunc(ds.Activity, func(a Activity) bool {
				return a.PlayerID == p.ID && a.Day >= c-7 && a.Day < c
			}) {
				want = append(want, c)
			}
		}
		if !slices.Equal(p.Cutoffs, want) {
			t.Fatalf("%s cutoffs = %v, want %v", p.ID, p.Cutoffs, want)
		}
		for _, c := range p.Cutoffs {
			if i >= len(ds.Scores) {
				t.Fatalf("scores end before %s day %d", p.ID, c)
			}
			checkScore(t, ds.Scores[i], p.ID, c, sumWindow(ser[p.ID], c, 30))
			i++
		}
	}
	if len(ds.Scores) != i {
		t.Fatalf("scores = %d, want %d", len(ds.Scores), i)
	}
}

func checkScore(t *testing.T, s Score, id string, day int32, dep30 float64) {
	t.Helper()
	if s.PlayerID != id || s.Day != day {
		t.Fatalf("score order: got (%s,%d), want (%s,%d)", s.PlayerID, s.Day, id, day)
	}
	if day%7 != 0 || s.Score < 0 || s.Score > 1 {
		t.Fatalf("%s day %d: not a Monday or score %v not in [0,1]", id, day, s.Score)
	}
	if dep30 <= 0 {
		if s.Reasons == nil || len(s.Reasons) != 0 {
			t.Fatalf("%s day %d: reasons %+v, want an empty list", id, day, s.Reasons)
		}
		return
	}
	want := []Reason{{Code: "deposits_30d", Weight: 1,
		Text: fmt.Sprintf("Deposited %s € in the last 30 days.", thousands(int(math.Round(dep30))))}}
	if !slices.Equal(s.Reasons, want) {
		t.Fatalf("%s day %d: reasons %+v, want %+v", id, day, s.Reasons, want)
	}
}

func checkRuleFlags(t *testing.T, ds Dataset) {
	t.Helper()
	ser := recompute(ds)
	var want []RuleFlag
	for _, p := range ds.Players {
		for _, c := range p.Cutoffs {
			if sumWindow(ser[p.ID], c, 30) > 2000 {
				want = append(want, RuleFlag{p.ID, c, testRuleID, "Deposits over 2,000 € in 30 days"})
			}
		}
	}
	if !slices.Equal(ds.RuleFlags, want) {
		t.Fatalf("rule flags = %d rows, want %d: one per eligible cutoff with deposits30 > 2000", len(ds.RuleFlags), len(want))
	}
}

func checkSample(t *testing.T, ds Dataset) {
	t.Helper()
	n := len(ds.Sample)
	if n < 10 || n > 20 {
		t.Fatalf("sample size = %d, want 10..20", n)
	}
	if !slices.IsSortedFunc(ds.Sample, func(a, b SampleRow) int { return strings.Compare(a.PlayerID, b.PlayerID) }) {
		t.Error("sample not sorted by PlayerID")
	}
	seenPos, seenID := map[int32]bool{}, map[string]bool{}
	for _, r := range ds.Sample {
		if r.Position < 1 || int(r.Position) > n || seenPos[r.Position] || seenID[r.PlayerID] {
			t.Fatalf("bad sample row %+v", r)
		}
		seenPos[r.Position], seenID[r.PlayerID] = true, true
		if !slices.Contains([]string{"model", "rules", "both"}, r.Source) {
			t.Fatalf("bad source %q", r.Source)
		}
	}
}

func TestGenerate_Calibration(t *testing.T) {
	ds := Generate(1)
	flagged := firstFlagDays(ds)
	chase := map[string]bool{}
	for _, s := range ds.Sessions {
		if s.IsChase {
			chase[s.PlayerID] = true
		}
	}
	var escFlag, ordFlag, escChase, ordChase int
	for _, p := range ds.Players {
		_, f := flagged[p.ID]
		switch {
		case p.Escalating:
			escFlag += b2i(f)
			escChase += b2i(chase[p.ID])
		default:
			ordFlag += b2i(f)
			ordChase += b2i(chase[p.ID])
		}
	}
	t.Logf("escalating flagged=%d chase=%d; ordinary flagged=%d chase=%d", escFlag, escChase, ordFlag, ordChase)
	if escFlag < 10 || ordFlag > 3 || escChase < 10 || ordChase != 0 {
		t.Fatalf("calibration off: escFlag=%d ordFlag=%d escChase=%d ordChase=%d", escFlag, ordFlag, escChase, ordChase)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestGenerate_ModelEarlierThanRule(t *testing.T) {
	ds := Generate(1)
	flagged := firstFlagDays(ds)
	var hit, esc int
	for _, p := range ds.Players {
		first, ok := flagged[p.ID]
		if !p.Escalating || !ok {
			continue
		}
		esc++
		if inTop10(ds, first-7, p.ID) {
			hit++
		}
	}
	t.Logf("escalating flagged=%d, in top 10 at first_rule_day-7: %d", esc, hit)
	if esc < 10 || hit < 10 {
		t.Fatalf("model earlier for %d of %d escalating flagged players, want at least 10 of at least 10", hit, esc)
	}
}

func inTop10(ds Dataset, cutoff int32, id string) bool {
	var rows []Score
	for _, s := range ds.Scores {
		if s.Day == cutoff {
			rows = append(rows, s)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Score > rows[j].Score })
	return slices.ContainsFunc(rows[:min(10, len(rows))], func(s Score) bool { return s.PlayerID == id })
}

func recompute(ds Dataset) map[string][]float64 {
	dep := map[string][]float64{}
	for _, p := range ds.Players {
		dep[p.ID] = make([]float64, p.LastDay+1)
	}
	for _, a := range ds.Activity {
		dep[a.PlayerID][a.Day] = a.DepositsEUR
	}
	return dep
}

func ruleScore(dep30 float64) float64 { return math.Round(dep30/(dep30+2000)*1e4) / 1e4 }

func checkScoreValues(t *testing.T, ds Dataset) {
	t.Helper()
	dep := recompute(ds)
	for _, s := range ds.Scores {
		if want := ruleScore(sumWindow(dep[s.PlayerID], s.Day, 30)); s.Score != want {
			t.Fatalf("%s day %d: score %v, want %v", s.PlayerID, s.Day, s.Score, want)
		}
	}
}

func checkActivityValues(t *testing.T, ds Dataset) {
	t.Helper()
	type key struct {
		id  string
		day int32
	}
	dep := map[key]float64{}
	for _, s := range ds.Sessions {
		dep[key{s.PlayerID, s.Day}] += s.DepositsEUR
	}
	for _, a := range ds.Activity {
		if math.Abs(a.DepositsEUR-dep[key{a.PlayerID, a.Day}]) > 1e-9 {
			t.Fatalf("%s day %d: activity deposits %v != sessions %v", a.PlayerID, a.Day, a.DepositsEUR, dep[key{a.PlayerID, a.Day}])
		}
	}
}

func checkSampleContent(t *testing.T, ds Dataset) {
	t.Helper()
	ser := recompute(ds)
	type row struct {
		id string
		k  float64
	}
	var byScore, byFlags []row
	for _, p := range ds.Players {
		if !slices.Contains(p.Cutoffs, 119) {
			continue
		}
		byScore = append(byScore, row{p.ID, ruleScore(sumWindow(ser[p.ID], 119, 30))})
		var n float64
		for _, c := range p.Cutoffs {
			if c <= 119 && sumWindow(ser[p.ID], c, 30) > 2000 {
				n++
			}
		}
		if n > 0 {
			byFlags = append(byFlags, row{p.ID, n})
		}
	}
	top := func(rows []row) []string {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].k > rows[j].k })
		var ids []string
		for _, r := range rows[:min(10, len(rows))] {
			ids = append(ids, r.id)
		}
		return ids
	}
	model, rules := top(byScore), top(byFlags)
	want := map[string]string{}
	for _, id := range model {
		want[id] = "model"
	}
	for _, id := range rules {
		if want[id] == "model" {
			want[id] = "both"
		} else {
			want[id] = "rules"
		}
	}
	if len(ds.Sample) != len(want) {
		t.Fatalf("sample has %d rows, want %d", len(ds.Sample), len(want))
	}
	for _, r := range ds.Sample {
		if want[r.PlayerID] != r.Source {
			t.Errorf("%s source %q, want %q", r.PlayerID, r.Source, want[r.PlayerID])
		}
	}
}

func TestGenerate_FirstAndLastDayActive(t *testing.T) {
	ds := Generate(1)
	have := map[string]map[int32]bool{}
	for _, a := range ds.Activity {
		if have[a.PlayerID] == nil {
			have[a.PlayerID] = map[int32]bool{}
		}
		have[a.PlayerID][a.Day] = true
	}
	for _, p := range ds.Players {
		if !have[p.ID][p.FirstDay] || !have[p.ID][p.LastDay] {
			t.Errorf("%s: first day %d active=%v, last day %d active=%v", p.ID, p.FirstDay, have[p.ID][p.FirstDay], p.LastDay, have[p.ID][p.LastDay])
		}
	}
}

func TestGenerate_RuleFalsePositives(t *testing.T) {
	ds := Generate(1)
	var rules int
	for _, r := range ds.Sample {
		if r.Source == "rules" {
			rules++
		}
	}
	if rules < 1 {
		t.Errorf("review_sample has %d rules-only rows, want at least 1", rules)
	}
}

func TestReasons(t *testing.T) {
	for dep, want := range map[float64]string{
		2345.4: "Deposited 2,345 € in the last 30 days.", 640: "Deposited 640 € in the last 30 days.",
	} {
		if rs := reasons(dep); !slices.Equal(rs, []Reason{{Code: "deposits_30d", Text: want, Weight: 1}}) {
			t.Errorf("reasons(%v) = %+v", dep, rs)
		}
	}
	if b, err := json.Marshal(reasons(0)); err != nil || string(b) != "[]" {
		t.Errorf("reasons(0) = %s (%v), want []", b, err)
	}
}

func TestGenerate_MoneyHasTwoDecimals(t *testing.T) {
	ds := Generate(1)
	check := func(what string, v float64) {
		if v != round2(v) {
			t.Fatalf("%s = %v, not rounded to cents", what, v)
		}
	}
	for _, s := range ds.Sessions {
		check(s.PlayerID+" session deposits_eur", s.DepositsEUR)
		check(s.PlayerID+" session net_result_eur", s.NetResultEUR)
	}
	for _, a := range ds.Activity {
		check(a.PlayerID+" activity deposits_eur", a.DepositsEUR)
		check(a.PlayerID+" activity net_result_eur", a.NetResultEUR)
	}
}

func TestIsChase(t *testing.T) {
	for _, c := range []struct {
		dur, dep int32
		net      float64
		want     bool
	}{{7200, 3, -0.01, true}, {7199, 3, -1, false}, {7200, 2, -1, false}, {7200, 3, 0, false}} {
		if got := IsChase(c.dur, c.dep, c.net); got != c.want {
			t.Errorf("IsChase(%d,%d,%v) = %v, want %v", c.dur, c.dep, c.net, got, c.want)
		}
	}
}

func TestDerive_NoDeposits(t *testing.T) {
	players := []Player{
		{ID: "A", Operator: "P1", LastDay: 10, Cutoffs: []int32{7, 14}},
		{ID: "B", Operator: "P1", LastDay: 10, Cutoffs: []int32{7, 14}},
	}
	var act []Activity
	for _, p := range players {
		for d := int32(0); d <= 10; d++ {
			act = append(act, Activity{PlayerID: p.ID, Day: d, SessionsN: 1})
		}
	}
	ds := Derive("2024-01-01", players, nil, act, 14, 1)
	if len(ds.RuleFlags) != 0 || len(ds.Scores) != 4 {
		t.Fatalf("rule flags = %d, scores = %d, want 0 and 4", len(ds.RuleFlags), len(ds.Scores))
	}
	for _, s := range ds.Scores {
		if s.Score != 0 || math.IsNaN(s.Score) {
			t.Fatalf("%s day %d score = %v, want 0", s.PlayerID, s.Day, s.Score)
		}
	}
}

func TestDerive_SampleUsesGivenDefaultDay(t *testing.T) {
	const day = 63
	ds := Generate(1)
	d := Derive(ds.DayZero, ds.Players, ds.Sessions, ds.Activity, day, 1)
	var rows []Score
	for _, s := range d.Scores {
		if s.Day == day {
			rows = append(rows, s)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Score > rows[j].Score })
	var want, got []string
	for _, s := range rows[:min(10, len(rows))] {
		want = append(want, s.PlayerID)
	}
	for _, r := range d.Sample {
		if r.Source == "model" || r.Source == "both" {
			got = append(got, r.PlayerID)
		}
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("model list = %v, want top 10 at day %d %v", got, day, want)
	}
}

func TestDerive_WindowExcludesTheCutoffDay(t *testing.T) {
	players := []Player{{ID: "A", Operator: "P1", LastDay: 35, Cutoffs: []int32{35}}}
	act := []Activity{
		{PlayerID: "A", Day: 4, DepositsEUR: 100},
		{PlayerID: "A", Day: 5, DepositsEUR: 1000},
		{PlayerID: "A", Day: 34, DepositsEUR: 1000},
		{PlayerID: "A", Day: 35, DepositsEUR: 500},
	}
	ds := Derive("2024-01-01", players, nil, act, 35, 1)
	if len(ds.Scores) != 1 || ds.Scores[0].Score != 0.5 || len(ds.RuleFlags) != 0 {
		t.Fatalf("scores = %+v, flags = %+v, want one score 0.5 and no flag", ds.Scores, ds.RuleFlags)
	}
}

func TestDerive_SampleOnlyEligible(t *testing.T) {
	players := []Player{
		{ID: "A", Operator: "P1", LastDay: 6, Cutoffs: []int32{7, 14, 21, 28}},
		{ID: "B", Operator: "P1", LastDay: 34, Cutoffs: []int32{35}},
	}
	act := []Activity{
		{PlayerID: "A", Day: 6, DepositsEUR: 5000},
		{PlayerID: "B", Day: 34, DepositsEUR: 3000},
	}
	ds := Derive("2024-01-01", players, nil, act, 35, 1)
	if want := []SampleRow{{PlayerID: "B", Source: "both", Position: 1, AsOfDay: 35}}; !slices.Equal(ds.Sample, want) {
		t.Errorf("sample = %+v, want %+v", ds.Sample, want)
	}
}

func TestGenerate_WeeklyCoverage(t *testing.T) {
	ds := Generate(1)
	scored := map[string]bool{}
	for _, s := range ds.Scores {
		if s.Day == 119 {
			scored[s.PlayerID] = true
		}
	}
	perBrand := map[string]int{}
	for _, p := range ds.Players {
		if scored[p.ID] {
			perBrand[p.Operator]++
		}
	}
	t.Logf("scored at day 119: %d, per brand %v", len(scored), perBrand)
	for i := 1; i <= 5; i++ {
		if op := fmt.Sprintf("P%d", i); perBrand[op] < 15 {
			t.Errorf("%s has %d scored players at day 119, want at least 15", op, perBrand[op])
		}
	}
	if len(scored) == len(ds.Players) {
		t.Error("every player is scored at day 119, want at least one without a score")
	}
}

func TestScore_AsOfOnly(t *testing.T) {
	mk := func(extra []Activity) Dataset {
		var mondays []int32
		for c := int32(7); c <= 805; c += 7 {
			mondays = append(mondays, c)
		}
		players := []Player{{ID: "A", Operator: "P1", LastDay: 800, Cutoffs: mondays}, {ID: "B", Operator: "P1", LastDay: 800, Cutoffs: mondays}}
		var act []Activity
		for _, p := range players {
			for d := int32(0); d <= 800; d++ {
				a := Activity{PlayerID: p.ID, Day: d, SessionsN: 1}
				if p.ID == "A" && d >= 40 && d <= 50 {
					a.DepositsEUR = 100
				}
				act = append(act, a)
			}
		}
		for _, e := range extra {
			act[int(e.Day)+801] = e
		}
		return Derive("2024-01-01", players, nil, act, 119, 1)
	}
	base := mk(nil)
	later := mk([]Activity{{PlayerID: "B", Day: 700, SessionsN: 1, DepositsEUR: 90000}})
	for i, s := range base.Scores {
		if s.PlayerID == "A" && s.Day == 56 {
			if want := ruleScore(1100); s.Score != want {
				t.Fatalf("A day 56 score %v, want %v", s.Score, want)
			}
		}
		if s.Day <= 700 && !reflect.DeepEqual(s, later.Scores[i]) {
			t.Fatalf("%s day %d changed after a later deposit: %+v vs %+v", s.PlayerID, s.Day, s, later.Scores[i])
		}
	}
}
