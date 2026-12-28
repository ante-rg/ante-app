package artifacts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
)

type pstate struct {
	firstDay  int32
	lastDay   int32
	scoreDays map[int32]bool
	actSeen   []bool
}

type validator struct {
	fo      *Folder
	players map[string]*pstate
	ops     map[string]bool
	scored  map[int]bool
}

const maxLastDay = 36500

var playerID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func bad(file string, row int, column, rule string) error {
	return &Error{File: file, Row: row, Column: column, Rule: rule}
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func (fo *Folder) Validate() error {
	v := &validator{fo: fo, players: map[string]*pstate{}, ops: map[string]bool{}, scored: map[int]bool{}}
	for _, step := range []func() error{
		v.players1, v.scores, v.activity, v.sessions, v.flags, v.sample, v.card,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (v *validator) players1() error {
	err := v.fo.Players(func(row int, p Player) error {
		switch {
		case !playerID.MatchString(p.PlayerID):
			return bad(FilePlayers, row, "player_id", "must be 1 to 64 letters, digits, _ or -")
		case v.players[p.PlayerID] != nil:
			return bad(FilePlayers, row, "player_id", "must be unique")
		case p.OperatorCode == "":
			return bad(FilePlayers, row, "operator_code", "must not be empty")
		case p.LastDay < 0:
			return bad(FilePlayers, row, "last_day", "must be 0 or more")
		case p.LastDay > maxLastDay:
			return bad(FilePlayers, row, "last_day", fmt.Sprintf("must be at most %d", maxLastDay))
		case p.FirstDay < 0 || p.FirstDay > p.LastDay:
			return bad(FilePlayers, row, "first_day", "must be between 0 and last_day")
		case p.SessionCount < 0:
			return bad(FilePlayers, row, "session_count", "must be 0 or more")
		case p.DepositCount < 0:
			return bad(FilePlayers, row, "deposit_count", "must be 0 or more")
		}
		v.players[p.PlayerID] = &pstate{firstDay: p.FirstDay, lastDay: p.LastDay}
		v.ops[p.OperatorCode] = true
		return nil
	})
	if err == nil && len(v.players) == 0 {
		return &Error{File: FilePlayers, Rule: "must have at least one row"}
	}
	return err
}

func (v *validator) player(file string, row int, id string) (*pstate, error) {
	ps := v.players[id]
	if ps == nil {
		return nil, bad(file, row, "player_id", "must exist in players.parquet")
	}
	return ps, nil
}

func (v *validator) playerDay(file string, row int, id string, day int32) (*pstate, error) {
	ps, err := v.player(file, row, id)
	if err == nil && (day < ps.firstDay || day > ps.lastDay) {
		err = bad(file, row, "day", "must be between the player's first_day and last_day")
	}
	return ps, err
}

const notCutoff = "must be divisible by 7"

const reasonShape = "each reason needs a string code, a string text and a number weight"

func jsonKind(raw json.RawMessage) byte {
	if t := bytes.TrimSpace(raw); len(t) > 0 {
		return t[0]
	}
	return 0
}

func reasonsOK(raw string) string {
	var rs []json.RawMessage
	if json.Unmarshal([]byte(raw), &rs) != nil || rs == nil {
		return "must be a JSON array"
	}
	if len(rs) > 3 {
		return "must have at most 3 reasons"
	}
	for _, r := range rs {
		var m map[string]json.RawMessage
		if json.Unmarshal(r, &m) != nil || m == nil {
			return "each reason must be an object"
		}
		if jsonKind(m["code"]) != '"' || jsonKind(m["text"]) != '"' || !isNumber(m["weight"]) {
			return reasonShape
		}
	}
	var all []map[string]any
	_ = json.Unmarshal([]byte(raw), &all)
	for _, m := range all {
		for _, k := range []string{"code", "text"} {
			if strings.ContainsRune(m[k].(string), 0) {
				return "must not contain a NUL character"
			}
		}
	}
	return ""
}

func isNumber(raw json.RawMessage) bool {
	var f float64
	return jsonKind(raw) != '"' && json.Unmarshal(raw, &f) == nil && jsonKind(raw) != 'n'
}

func (v *validator) scores() error {
	return v.fo.Scores(func(row int, s Score) error {
		ps, err := v.player(FileScores, row, s.PlayerID)
		if err != nil {
			return err
		}
		switch {
		case s.Day%7 != 0:
			return bad(FileScores, row, "day", notCutoff)
		case s.Day <= ps.firstDay || s.Day > ps.lastDay+7:
			return bad(FileScores, row, "day", "must be after first_day and at most 7 days after last_day")
		case ps.scoreDays[s.Day]:
			return bad(FileScores, row, "day", "must be unique per player")
		case !finite(s.Score) || s.Score < 0 || s.Score > 1:
			return bad(FileScores, row, "score", "must be between 0 and 1")
		}
		if ps.scoreDays == nil {
			ps.scoreDays = map[int32]bool{}
		}
		ps.scoreDays[s.Day] = true
		v.scored[int(s.Day)] = true
		if rule := reasonsOK(s.Reasons); rule != "" {
			return bad(FileScores, row, "reasons", rule)
		}
		return nil
	})
}

func (v *validator) activity() error {
	return v.fo.Activity(func(row int, a Activity) error {
		ps, err := v.playerDay(FileActivity, row, a.PlayerID, a.Day)
		if err != nil {
			return err
		}
		if ps.actSeen == nil {
			ps.actSeen = make([]bool, int(ps.lastDay)+1)
		}
		if ps.actSeen[a.Day] {
			return bad(FileActivity, row, "day", "must be unique per player")
		}
		ps.actSeen[a.Day] = true
		for _, c := range []struct {
			name string
			ok   bool
		}{
			{"deposits_n", a.DepositsN >= 0},
			{"deposits_eur", finite(a.DepositsEUR) && a.DepositsEUR >= 0},
			{"sessions_n", a.SessionsN >= 0},
			{"play_minutes", finite(a.PlayMinutes) && a.PlayMinutes >= 0},
			{"net_result_eur", finite(a.NetResultEUR)},
			{"chase_sessions_n", a.ChaseSessionsN >= 0},
		} {
			if !c.ok {
				return bad(FileActivity, row, c.name, "must be a finite number, and 0 or more where it is a count or an amount deposited or played")
			}
		}
		return nil
	})
}

func (v *validator) sessions() error {
	seen := map[struct {
		p *pstate
		n int32
	}]bool{}
	return v.fo.Sessions(func(row int, s Session) error {
		ps, err := v.playerDay(FileSessions, row, s.PlayerID, s.Day)
		if err != nil {
			return err
		}
		k := struct {
			p *pstate
			n int32
		}{ps, s.SessionNo}
		switch {
		case seen[k]:
			return bad(FileSessions, row, "session_no", "must be unique per player")
		case s.DurationS < 0:
			return bad(FileSessions, row, "duration_s", "must be 0 or more")
		case s.DepositsN < 0:
			return bad(FileSessions, row, "deposits_n", "must be 0 or more")
		case !finite(s.DepositsEUR) || s.DepositsEUR < 0:
			return bad(FileSessions, row, "deposits_eur", "must be a finite number of 0 or more")
		case !finite(s.NetResultEUR):
			return bad(FileSessions, row, "net_result_eur", "must be a finite number")
		}
		seen[k] = true
		return nil
	})
}

func (v *validator) flags() error {
	seen := map[struct {
		p    *pstate
		day  int32
		rule string
	}]bool{}
	return v.fo.RuleFlags(func(row int, r RuleFlag) error {
		ps, err := v.player(FileFlags, row, r.PlayerID)
		if err != nil {
			return err
		}
		k := struct {
			p    *pstate
			day  int32
			rule string
		}{ps, r.Day, r.RuleID}
		switch {
		case r.Day%7 != 0:
			return bad(FileFlags, row, "day", notCutoff)
		case r.Day <= ps.firstDay:
			return bad(FileFlags, row, "day", "must be after first_day")
		case r.RuleID == "":
			return bad(FileFlags, row, "rule_id", "must not be empty")
		case r.RuleText == "":
			return bad(FileFlags, row, "rule_text", "must not be empty")
		case seen[k]:
			return bad(FileFlags, row, "rule_id", "must be unique per player and day")
		}
		seen[k] = true
		return nil
	})
}

func (v *validator) sample() error {
	seen := map[*pstate]bool{}
	pos := map[int32]bool{}
	err := v.fo.Sample(func(row int, s Sample) error {
		ps, err := v.player(FileSample, row, s.PlayerID)
		if err != nil {
			return err
		}
		switch {
		case seen[ps]:
			return bad(FileSample, row, "player_id", "must be unique")
		case s.Source != "model" && s.Source != "rules" && s.Source != "both":
			return bad(FileSample, row, "source", "must be model, rules or both")
		case s.Position < 1 || pos[s.Position]:
			return bad(FileSample, row, "position", "must be 1 or more and unique")
		case !ps.scoreDays[s.AsOfDay]:
			return bad(FileSample, row, "as_of_day", "must be a week in which the player has a score")
		}
		seen[ps], pos[s.Position] = true, true
		return nil
	})
	if err != nil {
		return err
	}
	for p := int32(1); p <= int32(len(pos)); p++ {
		if !pos[p] {
			return bad(FileSample, 0, "position", "must be exactly 1..n with no gaps")
		}
	}
	return nil
}
