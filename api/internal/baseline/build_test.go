package baseline

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ante-rg/ante-app/api/internal/fakeartifacts"
)

type csvRow struct{ Order, TS, Type, Bet, Win, Amt, Bal, Game, Fund, Event string }

func r(order int, ts, typ, bet, win, amt, bal string) csvRow {
	return csvRow{fmt.Sprint(order), ts, typ, bet, win, amt, bal, "g", "REAL", "e"}
}

func noGame(x csvRow) csvRow { x.Game = ""; return x }

func noEvent(x csvRow) csvRow { x.Event = ""; return x }

func withFund(x csvRow, f string) csvRow { x.Fund = f; return x }

func noFund(x csvRow) csvRow { x.Fund = ""; return x }

func writeAccount(t *testing.T, path string, rows []csvRow) {
	t.Helper()
	var b strings.Builder
	b.WriteString(accountHeader)
	for _, x := range rows {
		fmt.Fprintf(&b, "9911223344,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n", x.Event, x.Order, x.TS, x.Type, x.Game, x.Bet, x.Win, x.Amt, x.Bal, x.Fund)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

const (
	testNet    = "4455"
	testPlayer = "9911223344"
)

func fixture(t *testing.T, currency string, rows []csvRow) string {
	t.Helper()
	root := t.TempDir()
	writeBatch(t, root, "b1", []currencyRow{
		{NetID: "7", PlayerID: "1", Currency: "EUR"},
		{NetID: testNet, PlayerID: testPlayer, Currency: currency},
	})
	writeAccount(t, filepath.Join(root, "b1", "csv", "7", "1.csv"), []csvRow{r(1, "2021-11-01T00:00:00Z", "status", "", "", "", "0")})
	writeAccount(t, filepath.Join(root, "b1", "csv", testNet, testPlayer+".csv"), rows)
	return root
}

func built(t *testing.T, currency string, rows []csvRow) (fakeartifacts.Player, []fakeartifacts.Session, []fakeartifacts.Activity) {
	t.Helper()
	ps, ss, act, err := build(fixture(t, currency, rows), 2)
	if err != nil {
		t.Fatal(err)
	}
	var p fakeartifacts.Player
	for _, x := range ps {
		if x.Operator == "P2" {
			p = x
		}
	}
	var ms []fakeartifacts.Session
	for _, s := range ss {
		if s.PlayerID == p.ID {
			ms = append(ms, s)
		}
	}
	var ma []fakeartifacts.Activity
	for _, a := range act {
		if a.PlayerID == p.ID {
			ma = append(ma, a)
		}
	}
	return p, ms, ma
}

func TestBuild_Sessions(t *testing.T) {
	_, ss, _ := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T03:00:00Z", "ROUND", "1", "0", "", "99"),
		r(2, "2021-11-01T03:59:00Z", "ROUND", "1", "0", "", "98"),
		r(3, "2021-11-01T05:00:00Z", "ROUND", "1", "0", "", "97"),
		r(4, "2021-11-02T06:00:00Z", "ROUND", "1", "0", "", "96"),
		r(5, "2021-11-03T10:00:00Z", "DepositWithdraw", "", "", "10", "50"),
		r(6, "2021-11-03T10:50:00Z", "DepositWithdraw", "", "", "10", "50"),
		r(7, "2021-11-03T11:40:00Z", "DepositWithdraw", "", "", "10", "50"),
		r(8, "2021-11-03T12:30:00Z", "ROUND", "5", "1", "", "46"),
		r(9, "2021-11-04T10:00:00Z", "ROUND", "1", "4", "", "49"),
	})
	if len(ss) != 5 {
		t.Fatalf("got %d sessions: %+v", len(ss), ss)
	}
	if !ss[0].IsNight || ss[0].DurationS != 59*60 || !ss[1].IsNight || ss[2].IsNight || ss[0].No != 1 || ss[1].No != 2 {
		t.Errorf("night/duration: %+v %+v %+v", ss[0], ss[1], ss[2])
	}
	if !ss[3].IsChase || ss[3].DepositsN != 3 || ss[3].DurationS != 9000 || ss[3].NetResultEUR != -4 {
		t.Errorf("chase: %+v", ss[3])
	}
	if ss[4].IsChase || ss[4].NetResultEUR != 3 {
		t.Errorf("win: %+v", ss[4])
	}
}

func TestBuild_MoneyAndCurrency(t *testing.T) {
	_, ss, _ := built(t, "PLN", []csvRow{
		r(1, "2021-11-10T10:00:00Z", "DepositWithdraw", "", "", "100.00", "1"),
		r(2, "2021-11-10T11:30:00Z", "ROUND", "10", "0", "", "1"),
		r(3, "2021-11-10T11:31:00Z", "FreeRound", "", "5", "", "1"),
		r(4, "2021-11-10T11:32:00Z", "GameAction:fbwin", "", "100", "", "1"),
		r(5, "2021-11-10T11:33:00Z", "BetRefund", "100", "", "100", "1"),
		r(6, "2021-11-10T11:34:00Z", "WithdrawalReserved", "", "", "100", "1"),
		r(7, "2021-11-10T11:35:00Z", "WithdrawalCancelled", "", "", "100", "1"),
	})
	if len(ss) != 2 {
		t.Fatalf("got %d sessions: %+v", len(ss), ss)
	}
	if ss[0].DepositsEUR != 22.31 || ss[0].DepositsN != 1 {
		t.Errorf("PLN deposit: %+v", ss[0])
	}
	if ss[1].NetResultEUR != -2.23 || ss[1].DepositsN != 0 || ss[1].DepositsEUR != 0 || ss[1].DurationS != 0 {
		t.Errorf("round: %+v", ss[1])
	}
}

func TestBuild_ConvertedBalanceIsRounded(t *testing.T) {
	_, _, act := built(t, "PLN", []csvRow{r(1, "2021-11-10T10:00:00Z", "ROUND", "1", "0", "", "100.00")})
	if len(act) != 1 || act[0].EndBalanceEUR != 22.31 {
		t.Errorf("activity: %+v, want EndBalanceEUR 22.31", act)
	}
}

func TestBuild_SessionSplitAtSixtyMinutes(t *testing.T) {
	_, ss, _ := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9"),
		r(2, "2021-11-01T11:00:00Z", "ROUND", "1", "0", "", "9"),
		r(3, "2021-11-01T12:01:00Z", "ROUND", "1", "0", "", "9"),
	})
	if len(ss) != 2 || ss[0].DurationS != 3600 || ss[1].DurationS != 0 {
		t.Errorf("sessions: %+v", ss)
	}
}

func TestBuild_NonQualifyingRowsDoNotBridge(t *testing.T) {
	_, ss, _ := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9"),
		r(2, "2021-11-01T10:45:00Z", "selfexclusevOn", "", "", "", "9"),
		r(3, "2021-11-01T11:30:00Z", "ROUND", "1", "0", "", "9"),
	})
	if len(ss) != 2 {
		t.Errorf("status row bridged the sessions: %+v", ss)
	}
}

func TestBuild_FreeRoundNeverOpensSession(t *testing.T) {
	_, ss, _ := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T10:00:00Z", "FreeRound", "", "7", "", "9"),
		r(2, "2021-11-01T10:10:00Z", "ROUND", "1", "0", "", "9"),
		r(3, "2021-11-01T10:20:00Z", "FreeRound", "", "7", "", "9"),
	})
	if len(ss) != 1 || ss[0].NetResultEUR != -1 || ss[0].DurationS != 0 {
		t.Errorf("sessions: %+v", ss)
	}
}

func TestBuild_RoundNeedsGameAndFunding(t *testing.T) {
	p, ss, _ := built(t, "EUR", []csvRow{
		noGame(r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9")),
		noFund(r(2, "2021-11-01T10:01:00Z", "ROUND", "1", "0", "", "9")),
	})
	if len(ss) != 0 || p.SessionCount != 0 || p.LastDay != 0 {
		t.Errorf("player %+v sessions %+v", p, ss)
	}
	_, ss, _ = built(t, "EUR", []csvRow{
		r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9"),
		noGame(r(2, "2021-11-01T10:01:00Z", "ROUND", "5", "0", "", "9")),
	})
	if len(ss) != 1 || ss[0].NetResultEUR != -1 || ss[0].DurationS != 0 {
		t.Errorf("sessions: %+v", ss)
	}
}

func TestBuild_RoundMustBeComplete(t *testing.T) {
	cases := map[string]csvRow{
		"empty bet":  r(1, "2021-11-01T10:00:00Z", "ROUND", "", "0", "", "9"),
		"empty win":  r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "", "", "9"),
		"no event":   noEvent(r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9")),
		"bad source": withFund(r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9"), "OTHER"),
	}
	for name, row := range cases {
		t.Run(name, func(t *testing.T) {
			_, ss, _ := built(t, "EUR", []csvRow{row})
			if len(ss) != 0 {
				t.Errorf("sessions: %+v", ss)
			}
		})
	}
	_, ss, _ := built(t, "EUR", []csvRow{withFund(r(1, "2021-11-01T10:00:00Z", "ROUND", "0", "0", "", "9"), "MIXED")})
	if len(ss) != 1 {
		t.Errorf("zero round with MIXED must qualify: %+v", ss)
	}
}

func TestBuild_SourceOrderGapSplits(t *testing.T) {
	_, ss, _ := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9"),
		r(2, "2021-11-01T10:01:00Z", "ROUND", "1", "0", "", "9"),
		r(5, "2021-11-01T10:02:00Z", "ROUND", "1", "0", "", "9"),
		r(6, "2021-11-01T10:03:00Z", "ROUND", "1", "0", "", "9"),
	})
	if len(ss) != 2 || ss[0].DurationS != 60 || ss[1].DurationS != 60 {
		t.Errorf("sessions: %+v", ss)
	}
}

func TestBuild_GapOnNonQualifyingRowSplits(t *testing.T) {
	_, ss, _ := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9"),
		r(2, "2021-11-01T10:01:00Z", "selfexclusevOn", "", "", "", "9"),
		r(4, "2021-11-01T10:02:00Z", "selfexclusevOn", "", "", "", "9"),
		r(5, "2021-11-01T10:03:00Z", "ROUND", "1", "0", "", "9"),
	})
	if len(ss) != 2 {
		t.Errorf("sessions: %+v", ss)
	}
}

func TestBuild_FirstOrderIsNotAGap(t *testing.T) {
	_, ss, _ := built(t, "EUR", []csvRow{
		r(7, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "9"),
		r(8, "2021-11-01T10:01:00Z", "ROUND", "1", "0", "", "9"),
	})
	if len(ss) != 1 {
		t.Errorf("sessions: %+v", ss)
	}
}

func TestBuild_FinancialOnlySession(t *testing.T) {
	p, ss, _ := built(t, "EUR", []csvRow{r(1, "2021-11-01T10:00:00Z", "DepositWithdraw", "", "", "25", "9")})
	if len(ss) != 1 || ss[0].DepositsN != 1 || ss[0].DepositsEUR != 25 || p.DepositCount != 1 {
		t.Errorf("player %+v sessions %+v", p, ss)
	}
}

func TestBuild_ZeroAmountAndWithdrawal(t *testing.T) {
	p, ss, _ := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T10:00:00Z", "DepositWithdraw", "", "", "0", "9"),
		r(2, "2021-11-01T12:00:00Z", "DepositWithdraw", "", "", "-30", "9"),
		r(3, "2021-11-01T12:20:00Z", "ROUND", "1", "0", "", "9"),
	})
	if len(ss) != 1 || ss[0].DepositsN != 0 || ss[0].DepositsEUR != 0 || ss[0].NetResultEUR != -1 ||
		ss[0].DurationS != 20*60 || p.DepositCount != 0 {
		t.Errorf("player %+v sessions %+v", p, ss)
	}
}

func TestBuild_DaysAndBalance(t *testing.T) {
	p, ss, act := built(t, "EUR", []csvRow{
		r(1, "2021-11-01T12:00:00Z", "ROUND", "1", "0", "", "10"),
		r(2, "2021-11-01T10:00:00Z", "selfexclusevOn", "", "", "", "20"),
		r(3, "2021-11-02T11:00:00Z", "ROUND", "1", "0", "", "30"),
		r(4, "2021-11-02T22:50:00Z", "ROUND", "1", "0", "", "40"),
		r(5, "2021-11-02T23:20:00Z", "ROUND", "1", "0", "", "45"),
		r(6, "2021-11-04T11:00:00Z", "ROUND", "1", "0", "", "50"),
	})
	if p.FirstDay != 0 || p.LastDay != 3 || p.SessionCount != 4 {
		t.Errorf("player: %+v", p)
	}
	if ss[0].Day != 0 || ss[0].DurationS != 0 || ss[0].NetResultEUR != -1 {
		t.Errorf("out of order: %+v", ss[0])
	}
	if ss[2].Day != 2 || ss[2].DurationS != 30*60 {
		t.Errorf("over midnight: %+v", ss[2])
	}
	want := []struct {
		day      int32
		sessions int32
		bal      float64
	}{{0, 1, 20}, {1, 1, 40}, {2, 1, 45}, {3, 1, 50}}
	if len(act) != len(want) {
		t.Fatalf("activity: %+v", act)
	}
	for i, w := range want {
		if act[i].Day != w.day || act[i].SessionsN != w.sessions || act[i].EndBalanceEUR != w.bal {
			t.Errorf("activity[%d] = %+v, want %+v", i, act[i], w)
		}
	}
}

func rounds(times ...string) []csvRow {
	rows := make([]csvRow, len(times))
	for i, ts := range times {
		rows[i] = r(i+1, ts, "ROUND", "1", "0", "", "9")
	}
	return rows
}

func TestBuild_Cutoffs(t *testing.T) {
	cases := []struct {
		name  string
		times []string
		want  []int32
	}{
		{"before the hour", []string{"2021-11-07T22:59:59Z"}, []int32{7}},
		{"ends exactly c - 1 h", []string{"2021-11-07T23:00:00Z"}, nil},
		{"exactly c - 7 days", []string{"2021-11-08T00:00:00Z"}, nil},
		{"just after c - 7 days", []string{"2021-11-08T00:00:01Z"}, []int32{14}},
		{"two sessions in one week", []string{"2021-11-09T10:00:00Z", "2021-11-11T10:00:00Z"}, []int32{14}},
		{"sessions out of order", []string{"2021-11-17T10:00:00Z", "2021-11-03T10:00:00Z", "2021-11-18T10:00:00Z"}, []int32{7, 21}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := rounds(tc.times...)
			for i := range rows {
				rows[i].Order = fmt.Sprint(2*i + 1)
			}
			p, ss, _ := built(t, "EUR", rows)
			if !slices.Equal(p.Cutoffs, tc.want) {
				t.Errorf("cutoffs = %v, want %v", p.Cutoffs, tc.want)
			}
			if tc.name == "ends exactly c - 1 h" && ss[0].Day != 7 {
				t.Errorf("Day = %d, want 7", ss[0].Day)
			}
		})
	}
}

func TestBuild_SelfExclusionEndsEligibility(t *testing.T) {
	cases := []struct {
		excluded string
		want     []int32
	}{
		{"2021-11-08T00:00:00Z", nil},
		{"2021-11-08T00:00:01Z", []int32{7}},
		{"2021-11-20T00:00:00Z", []int32{7, 14}},
	}
	for _, tc := range cases {
		t.Run(tc.excluded, func(t *testing.T) {
			rows := rounds("2021-11-03T10:00:00Z", "2021-11-10T10:00:00Z")
			rows = append(rows,
				r(3, "2021-12-01T00:00:00Z", "selfexclusevOn", "", "", "", "9"),
				r(4, tc.excluded, "selfexclusevOn", "", "", "", "9"))
			p, _, _ := built(t, "EUR", rows)
			if !slices.Equal(p.Cutoffs, tc.want) {
				t.Errorf("cutoffs = %v, want %v", p.Cutoffs, tc.want)
			}
		})
	}
}

func TestBuild_DayIsEndPlusOneHour(t *testing.T) {
	p, ss, act := built(t, "EUR", []csvRow{
		r(1, "2021-11-02T22:50:00Z", "ROUND", "1", "0", "", "10"),
		r(2, "2021-11-02T23:30:00Z", "ROUND", "1", "0", "", "20"),
	})
	if len(ss) != 1 || ss[0].Day != 2 || ss[0].IsNight {
		t.Errorf("sessions: %+v", ss)
	}
	if len(act) != 1 || act[0].Day != 2 || act[0].EndBalanceEUR != 20 {
		t.Errorf("activity: %+v", act)
	}
	if p.FirstDay != 1 || p.LastDay != 2 {
		t.Errorf("player: %+v", p)
	}
	_, ss, _ = built(t, "EUR", rounds("2021-11-02T05:50:00Z", "2021-11-02T06:30:00Z"))
	if len(ss) != 1 || !ss[0].IsNight {
		t.Errorf("night must use the start hour: %+v", ss)
	}
}

func TestBuild_EventBeforeDayZero(t *testing.T) {
	_, _, _, err := build(fixture(t, "EUR", rounds("2021-10-31T23:59:59Z")), 2)
	var e *Error
	if !errors.As(err, &e) || e.Column != "timestamp" || e.Rule != "before day zero" {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(e.Error(), "2021") {
		t.Errorf("error %q leaks the timestamp", e.Error())
	}
}

func TestBuild_NoCutoffAfterDataEnd(t *testing.T) {
	p, _, _ := built(t, "EUR", rounds("2026-10-30T10:00:00Z"))
	if len(p.Cutoffs) != 0 {
		t.Errorf("cutoffs = %v, want none", p.Cutoffs)
	}
	p, _, _ = built(t, "EUR", rounds("2026-10-21T10:00:00Z"))
	if !slices.Equal(p.Cutoffs, []int32{1820}) {
		t.Errorf("cutoffs = %v, want [1820]", p.Cutoffs)
	}
}

func TestBuild_PlayersCarryNoRealIDs(t *testing.T) {
	root := fixture(t, "EUR", []csvRow{r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "5")})
	ps, ss, act, err := build(root, 2)
	if err != nil {
		t.Fatal(err)
	}
	idRe := regexp.MustCompile(`^A\d{5}$`)
	var strs []string
	for _, v := range []any{ps, ss, act} {
		rv := reflect.ValueOf(v)
		for i := 0; i < rv.Len(); i++ {
			for j := 0; j < rv.Index(i).NumField(); j++ {
				if f := rv.Index(i).Field(j); f.Kind() == reflect.String {
					strs = append(strs, f.String())
				}
			}
		}
	}
	for _, s := range strs {
		if strings.Contains(s, testPlayer) || strings.Contains(s, testNet) {
			t.Errorf("real id in %q", s)
		}
	}
	for _, p := range ps {
		if !idRe.MatchString(p.ID) || (p.Operator != "P1" && p.Operator != "P2") {
			t.Errorf("player %+v", p)
		}
	}
}

func TestBuild_Errors(t *testing.T) {
	ok := r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "5")
	tests := []struct {
		name, cur string
		rows      []csvRow
		raw       string
		rule      string
	}{
		{"missing game_id", "EUR", nil, "player_id,event_id,event_order,timestamp,event_type,bet_amount,win_amount,amount,balance_after,funding_source\n", "game_id: missing column"},
		{"missing funding_source", "EUR", nil, "player_id,event_id,event_order,timestamp,event_type,game_id,bet_amount,win_amount,amount,balance_after\n", "funding_source: missing column"},
		{"missing event_id", "EUR", nil, "player_id,event_order,timestamp,event_type,game_id,bet_amount,win_amount,amount,balance_after,funding_source\n", "event_id: missing column"},
		{"order not increasing", "EUR", []csvRow{ok, r(1, "2021-11-01T11:00:00Z", "ROUND", "1", "0", "", "5")}, "", "must increase"},
		{"bad timestamp", "EUR", []csvRow{r(1, "2024-13-01", "ROUND", "1", "0", "", "5")}, "", "RFC 3339"},
		{"negative bet", "EUR", []csvRow{r(1, "2021-11-01T10:00:00Z", "ROUND", "-1", "0", "", "5")}, "", "must not be negative"},
		{"empty balance", "EUR", []csvRow{r(1, "2021-11-01T10:00:00Z", "ROUND", "1", "0", "", "")}, "", "must not be empty"},
		{"no events", "EUR", nil, "", "no events"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, tc.cur, tc.rows)
			if tc.raw != "" {
				p := filepath.Join(root, "b1", "csv", testNet, testPlayer+".csv")
				if err := os.WriteFile(p, []byte(tc.raw), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, _, _, err := build(root, 2)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("want *Error, got %v", err)
			}
			if !strings.Contains(e.Error(), tc.rule) || !strings.Contains(e.Error(), "account A0000") {
				t.Errorf("error %q lacks %q or the pseudonym", e.Error(), tc.rule)
			}
			for _, m := range []string{testPlayer, testNet, "csv", "2024-13", "2020-01-15", "2021-11-01"} {
				if strings.Contains(e.Error(), m) {
					t.Errorf("error %q leaks %q", e.Error(), m)
				}
			}
		})
	}
}

func TestBuild_MissingFileNamesFolder(t *testing.T) {
	parent := t.TempDir()
	_, _, _, err := build(filepath.Join(parent, "nope"), 2)
	if err == nil || !strings.Contains(err.Error(), "nope") || strings.Contains(err.Error(), parent) {
		t.Errorf("err = %v", err)
	}
}
