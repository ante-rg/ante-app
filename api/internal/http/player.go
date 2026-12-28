package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ante-rg/ante-app/api/internal/gen"
	"github.com/ante-rg/ante-app/api/internal/store"
)

var errPlayerNotFound = errors.New("player not found")

func playerNotFound() gen.Error {
	return gen.Error{Code: "not_found", Message: "Player not found"}
}

func dayPtr(d int32) *int {
	if d < 0 {
		return nil
	}
	v := int(d)
	return &v
}

func (s *Server) sampleDay(ctx context.Context, m activeModel, id string) (int32, error) {
	day, err := store.New(s.DB).GetSampleDay(ctx, store.GetSampleDayParams{ModelVersion: m.Version, PlayerID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errPlayerNotFound
	}
	return day, err
}

func (s *Server) playerRow(ctx context.Context, m activeModel, id string, day int32, blind bool) (store.GetPlayerCaseRow, int32, error) {
	if blind {
		var err error
		if day, err = s.sampleDay(ctx, m, id); err != nil {
			return store.GetPlayerCaseRow{}, 0, err
		}
	}
	row, err := store.New(s.DB).GetPlayerCase(ctx, store.GetPlayerCaseParams{ModelVersion: m.Version, Day: day, PlayerID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, day, errPlayerNotFound
	}
	return row, day, err
}

func (s *Server) GetPlayer(ctx context.Context, req gen.GetPlayerRequestObject) (gen.GetPlayerResponseObject, error) {
	m, err := s.loadActive(ctx)
	if errors.Is(err, errNoActiveModel) {
		return gen.GetPlayer404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(noActiveModel())}, nil
	}
	if errors.Is(err, errNoRanks) {
		return gen.GetPlayer404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(noRanks())}, nil
	}
	if err != nil {
		return nil, err
	}
	if req.Params.Mode != nil && !req.Params.Mode.Valid() {
		return gen.GetPlayer400JSONResponse{InvalidJSONResponse: gen.InvalidJSONResponse(gen.Error{Code: "bad_request", Message: "mode must be normal or blind"})}, nil
	}
	day, err := m.dayFor(req.Params.AsOfDay)
	if err != nil {
		return gen.GetPlayer400JSONResponse{InvalidJSONResponse: gen.InvalidJSONResponse(gen.Error{Code: "bad_request", Message: err.Error()})}, nil
	}
	blind := req.Params.Mode != nil && *req.Params.Mode == gen.GetPlayerParamsModeBlind
	r, day, err := s.playerRow(ctx, m, req.PlayerId, day, blind)
	if errors.Is(err, errPlayerNotFound) {
		return gen.GetPlayer404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(playerNotFound())}, nil
	}
	if err != nil {
		return nil, err
	}
	out := gen.PlayerCase{
		PlayerId:          r.PlayerID,
		OperatorCode:      r.OperatorCode,
		AsOfDay:           int(day),
		DaysObserved:      int(day - r.FirstDay),
		LastActiveDay:     dayPtr(r.LastActiveDay),
		SessionsToDate:    int(r.SessionsToDate),
		DepositsToDate:    int(r.DepositsToDate),
		DepositsEurToDate: &r.DepositsEurToDate,
		Meta:              m.meta(),
	}
	if blind {
		return gen.GetPlayer200JSONResponse(out), nil
	}
	out.FirstHighDay, out.FirstRuleFlagDay = dayPtr(r.FirstHighDay), dayPtr(r.FirstRuleFlagDay)
	if r.Rank.Valid {
		out.Band = new(gen.Band(r.Band.String))
		out.Rank, out.RankOf = new(int(r.Rank.Int32)), new(int(r.QueueSize.Int32))
		out.Score = &r.Score.Float32
		reasons := []gen.Reason{}
		if err := json.Unmarshal(r.Reasons, &reasons); err != nil {
			return nil, fmt.Errorf("decode reasons: %w", err)
		}
		out.Reasons = &reasons
	}
	flags, err := store.New(s.DB).ListPlayerRuleFlags(ctx, store.ListPlayerRuleFlagsParams{PlayerID: r.PlayerID, Day: day})
	if err != nil {
		return nil, err
	}
	rf := make([]struct {
		FirstDay int    `json:"first_day"`
		RuleId   string `json:"rule_id"`
		Text     string `json:"text"`
	}, len(flags))
	for i, f := range flags {
		rf[i].FirstDay, rf[i].RuleId, rf[i].Text = int(f.FirstDay), f.RuleID, f.RuleText
	}
	out.RuleFlags = &rf
	return gen.GetPlayer200JSONResponse(out), nil
}

func (s *Server) GetPlayerTimeline(ctx context.Context, req gen.GetPlayerTimelineRequestObject) (gen.GetPlayerTimelineResponseObject, error) {
	m, err := s.loadActive(ctx)
	if errors.Is(err, errNoActiveModel) {
		return gen.GetPlayerTimeline404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(noActiveModel())}, nil
	}
	if errors.Is(err, errNoRanks) {
		return gen.GetPlayerTimeline404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(noRanks())}, nil
	}
	if err != nil {
		return nil, err
	}
	if req.Params.Mode != nil && !req.Params.Mode.Valid() {
		return gen.GetPlayerTimeline400JSONResponse{InvalidJSONResponse: gen.InvalidJSONResponse(gen.Error{Code: "bad_request", Message: "mode must be normal or blind"})}, nil
	}
	day, err := m.dayFor(req.Params.AsOfDay)
	if err != nil {
		return gen.GetPlayerTimeline400JSONResponse{InvalidJSONResponse: gen.InvalidJSONResponse(gen.Error{Code: "bad_request", Message: err.Error()})}, nil
	}
	blind := req.Params.Mode != nil && *req.Params.Mode == gen.GetPlayerTimelineParamsModeBlind
	r, day, err := s.playerRow(ctx, m, req.PlayerId, day, blind)
	if errors.Is(err, errPlayerNotFound) {
		return gen.GetPlayerTimeline404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(playerNotFound())}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := store.New(s.DB).ListTimelineDays(ctx, store.ListTimelineDaysParams{
		PlayerID: r.PlayerID, Day: day,
	})
	if err != nil {
		return nil, err
	}
	days := make([]gen.TimelineDay, len(rows))
	for i, a := range rows {
		days[i] = gen.TimelineDay{
			Day:            int(a.Day),
			DepositsN:      new(int(a.DepositsN)),
			DepositsEur:    new(a.DepositsEur),
			SessionsN:      new(int(a.SessionsN)),
			PlayMinutes:    new(a.PlayMinutes),
			NetResultEur:   new(a.NetResultEur),
			ChaseSessionsN: new(int(a.ChaseSessionsN)),
		}
	}
	out := gen.Timeline{PlayerId: r.PlayerID, AsOfDay: int(day), Days: days, Meta: m.meta()}
	if blind {
		return gen.GetPlayerTimeline200JSONResponse(out), nil
	}
	out.FirstHighDay, out.FirstRuleFlagDay = dayPtr(r.FirstHighDay), dayPtr(r.FirstRuleFlagDay)
	srows, err := store.New(s.DB).ListTimelineScores(ctx, store.ListTimelineScoresParams{
		ModelVersion: m.Version, PlayerID: r.PlayerID, Day: day,
	})
	if err != nil {
		return nil, err
	}
	scores := make([]gen.TimelineScore, len(srows))
	for i, x := range srows {
		scores[i] = gen.TimelineScore{Day: int(x.Day), Score: x.Score, Band: gen.Band(x.Band)}
	}
	out.Scores = &scores
	return gen.GetPlayerTimeline200JSONResponse(out), nil
}
