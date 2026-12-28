package baseline

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ante-rg/ante-app/api/internal/fakeartifacts"
)

const DayZero = "2021-11-01"

var (
	zeroTime, _ = time.Parse(time.DateOnly, DayZero)
	dataEnd, _  = time.Parse(time.DateOnly, "2026-11-01")
)

func dayOf(ts time.Time) int32 { return int32(ts.Add(time.Hour).Sub(zeroTime) / (24 * time.Hour)) }

const (
	maxDay      = 36500
	sessionGap  = 60 * time.Minute
	requiredCol = "player_id event_id event_order timestamp event_type game_id bet_amount win_amount amount funding_source"
)

type Error struct {
	File   string
	Row    int
	Column string
	Rule   string
}

func (e *Error) Error() string {
	switch {
	case e.Row > 0:
		return fmt.Sprintf("%s: row %d: %s: %s", e.File, e.Row, e.Column, e.Rule)
	case e.Column != "":
		return fmt.Sprintf("%s: %s: %s", e.File, e.Column, e.Rule)
	default:
		return fmt.Sprintf("%s: %s", e.File, e.Rule)
	}
}

func Build(in string) ([]fakeartifacts.Player, []fakeartifacts.Session, []fakeartifacts.Activity, error) {
	return build(in, 5)
}

func build(in string, brands int) ([]fakeartifacts.Player, []fakeartifacts.Session, []fakeartifacts.Activity, error) {
	r, err := loadRates()
	if err != nil {
		return nil, nil, nil, err
	}
	accts, err := listAccounts(in, r, brands)
	if err != nil {
		return nil, nil, nil, err
	}
	var players []fakeartifacts.Player
	var sessions []fakeartifacts.Session
	for _, a := range accts {
		p, ss, err := readAccount(a, r)
		if err != nil {
			return nil, nil, nil, err
		}
		players, sessions = append(players, p), append(sessions, ss...)
	}
	return players, sessions, activity(sessions), nil
}

type event struct {
	line     int
	order    int64
	ts       time.Time
	eur      float64
	typ      string
	game     string
	fund     string
	hasIDs   bool
	hasBet   bool
	hasWin   bool
	bet, win float64
	amt      float64
}

func readAccount(a account, r rates) (p fakeartifacts.Player, ss []fakeartifacts.Session, err error) {
	file := "account " + a.ID
	bad := func(line int, column, rule string) error {
		return &Error{File: file, Row: line, Column: column, Rule: rule}
	}
	fh, err := os.Open(a.Path)
	if err != nil {
		return p, nil, bad(0, "", "cannot read file")
	}
	defer func() { _ = fh.Close() }()
	cr := csv.NewReader(fh)
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return p, nil, bad(0, "", "malformed csv")
	}
	col := map[string]int{}
	for i, h := range head {
		col[h] = i
	}
	for _, name := range strings.Fields(requiredCol) {
		if _, ok := col[name]; !ok {
			return p, nil, bad(0, name, "missing column")
		}
	}
	rate, ok := r.rate(a.Currency)
	if !ok {
		return p, nil, bad(0, "currency", "no EUR rate")
	}
	var evs []event
	for line := 1; ; line++ {
		rec, rerr := cr.Read()
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return p, nil, bad(line, "", "malformed csv")
		}
		e, err := parseEvent(rec, col, line, rate, bad)
		if err != nil {
			return p, nil, err
		}
		if n := len(evs); n > 0 && e.order <= evs[n-1].order {
			return p, nil, bad(line, "event_order", "must increase")
		}
		evs = append(evs, e)
	}
	if len(evs) == 0 {
		return p, nil, bad(0, "", "no events")
	}
	p = fakeartifacts.Player{ID: a.ID, Operator: a.Operator, FirstDay: math.MaxInt32}
	var ends []time.Time
	var excluded time.Time
	var cur *fakeartifacts.Session
	var minTs, maxTs, prevTs time.Time
	var dep, net float64
	gap := false
	closeSession := func() {
		if cur == nil {
			return
		}
		cur.DurationS = int32(maxTs.Sub(minTs) / time.Second)
		cur.DepositsEUR, cur.NetResultEUR = cents(dep), cents(net)
		cur.Day, ends = dayOf(maxTs), append(ends, maxTs)
		cur.IsChase = fakeartifacts.IsChase(cur.DurationS, cur.DepositsN, cur.NetResultEUR)
		ss = append(ss, *cur)
	}
	for i, e := range evs {
		if e.ts.Before(zeroTime) {
			return p, nil, bad(e.line, "timestamp", "before day zero")
		}
		day := dayOf(e.ts)
		if day > maxDay {
			return p, nil, bad(e.line, "timestamp", "out of range")
		}
		p.FirstDay, p.LastDay = min(p.FirstDay, day), max(p.LastDay, day)
		if e.typ == "selfexclusevOn" && (excluded.IsZero() || e.ts.Before(excluded)) {
			excluded = e.ts
		}
		if i > 0 && e.order != evs[i-1].order+1 {
			gap = true
		}
		if !e.qualifies() {
			continue
		}
		if cur == nil || gap || e.ts.Sub(prevTs) > sessionGap {
			closeSession()
			cur = &fakeartifacts.Session{PlayerID: a.ID, No: int32(len(ss) + 1)}
			minTs, maxTs, dep, net = e.ts, e.ts, 0, 0
		}
		gap, prevTs = false, e.ts
		if e.ts.Before(minTs) {
			minTs = e.ts
		}
		if e.ts.After(maxTs) {
			maxTs = e.ts
		}
		if e.typ == "ROUND" {
			net += (e.win - e.bet) * e.eur
		} else if e.amt > 0 {
			cur.DepositsN++
			p.DepositCount++
			dep += e.amt * e.eur
		}
	}
	closeSession()
	p.SessionCount = int32(len(ss))
	p.Cutoffs = cutoffs(ends, excluded)
	return p, ss, nil
}

func cutoffs(ends []time.Time, excluded time.Time) []int32 {
	var out []int32
	for _, end := range ends {
		c := (dayOf(end)/7 + 1) * 7
		at := zeroTime.AddDate(0, 0, int(c))
		if end.After(at.AddDate(0, 0, -7)) && !at.After(dataEnd) && (excluded.IsZero() || excluded.After(at)) {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var validFunding = map[string]bool{"REAL": true, "BONUS": true, "MIXED": true}

func (e event) qualifies() bool {
	switch e.typ {
	case "ROUND":
		return e.hasIDs && e.hasBet && e.hasWin && e.game != "" && validFunding[e.fund]
	case "DepositWithdraw":
		return e.amt != 0
	}
	return false
}

func parseEvent(rec []string, col map[string]int, line int, rate float64,
	bad func(int, string, string) error,
) (e event, err error) {
	get := func(name string) string {
		if i := col[name]; i < len(rec) {
			return rec[i]
		}
		return ""
	}
	num := func(name string, nonNeg bool) (float64, error) {
		s := get(name)
		if s == "" {
			return 0, nil
		}
		x, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, bad(line, name, "must be a finite number")
		}
		if nonNeg && x < 0 {
			return 0, bad(line, name, "must not be negative")
		}
		return x, nil
	}
	e = event{line: line, typ: get("event_type"), game: get("game_id"), fund: get("funding_source"), eur: rate,
		hasIDs: get("player_id") != "" && get("event_id") != "", hasBet: get("bet_amount") != "", hasWin: get("win_amount") != ""}
	if e.order, err = strconv.ParseInt(get("event_order"), 10, 64); err != nil {
		return e, bad(line, "event_order", "must be an integer")
	}
	if e.ts, err = time.Parse(time.RFC3339, get("timestamp")); err != nil {
		return e, bad(line, "timestamp", "must be an RFC 3339 time")
	}
	if e.bet, err = num("bet_amount", true); err != nil {
		return e, err
	}
	if e.win, err = num("win_amount", true); err != nil {
		return e, err
	}
	if e.amt, err = num("amount", false); err != nil {
		return e, err
	}
	return e, nil
}

func cents(x float64) float64 { return math.Round(x*100) / 100 }

func activity(ss []fakeartifacts.Session) []fakeartifacts.Activity {
	type dayKey struct {
		acct string
		day  int32
	}
	byDay := map[dayKey]*fakeartifacts.Activity{}
	for _, s := range ss {
		k := dayKey{s.PlayerID, s.Day}
		a := byDay[k]
		if a == nil {
			a = &fakeartifacts.Activity{PlayerID: s.PlayerID, Day: s.Day}
			byDay[k] = a
		}
		a.DepositsN += s.DepositsN
		a.DepositsEUR = cents(a.DepositsEUR + s.DepositsEUR)
		a.SessionsN++
		a.PlayMinutes += float64(s.DurationS) / 60
		a.NetResultEUR = cents(a.NetResultEUR + s.NetResultEUR)
		if s.IsChase {
			a.ChaseSessionsN++
		}
	}
	out := make([]fakeartifacts.Activity, 0, len(byDay))
	for _, a := range byDay {
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b fakeartifacts.Activity) int {
		if c := strings.Compare(a.PlayerID, b.PlayerID); c != 0 {
			return c
		}
		return int(a.Day) - int(b.Day)
	})
	return out
}
