package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ante-rg/ante-app/api/internal/auth"
	"github.com/ante-rg/ante-app/api/internal/gen"
	"github.com/ante-rg/ante-app/api/internal/store"
)

func queueBadRequest(msg string) gen.GetQueue400JSONResponse {
	return gen.GetQueue400JSONResponse{InvalidJSONResponse: gen.InvalidJSONResponse(gen.Error{Code: "bad_request", Message: msg})}
}

func parseBands(raw *string) ([]string, error) {
	if raw == nil {
		return []string{string(gen.High)}, nil
	}
	parts := strings.Split(*raw, ",")
	for _, b := range parts {
		if !gen.Band(b).Valid() {
			return nil, fmt.Errorf("unknown band %q", b)
		}
	}
	return parts, nil
}

func (s *Server) GetQueue(ctx context.Context, req gen.GetQueueRequestObject) (gen.GetQueueResponseObject, error) {
	p := req.Params
	m, err := s.loadActive(ctx)
	if errors.Is(err, errNoActiveModel) {
		return gen.GetQueue404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(noActiveModel())}, nil
	}
	if errors.Is(err, errNoRanks) {
		return gen.GetQueue404JSONResponse{NotFoundJSONResponse: gen.NotFoundJSONResponse(noRanks())}, nil
	}
	if err != nil {
		return nil, err
	}
	if p.Mode != nil && !p.Mode.Valid() {
		return queueBadRequest("mode must be normal or blind"), nil
	}
	if p.ReviewStatus != nil && !p.ReviewStatus.Valid() {
		return queueBadRequest("review_status must be all, pending or reviewed"), nil
	}
	day, err := m.dayFor(p.AsOfDay)
	if err != nil {
		return queueBadRequest(err.Error()), nil
	}
	var op, status pgtype.Text
	if p.Operator != nil {
		op = pgtype.Text{String: *p.Operator, Valid: true}
	}
	if p.ReviewStatus != nil && *p.ReviewStatus != gen.GetQueueParamsReviewStatusAll {
		status = pgtype.Text{String: string(*p.ReviewStatus), Valid: true}
	}
	if p.Mode != nil && *p.Mode == gen.GetQueueParamsModeBlind {
		return s.blindQueue(ctx, m, day, op, status)
	}
	bands, err := parseBands(p.Band)
	if err != nil {
		return queueBadRequest(err.Error()), nil
	}
	q := store.New(s.DB)
	c, err := q.QueueCounts(ctx, store.QueueCountsParams{ModelVersion: m.Version, Day: day})
	if err != nil {
		return nil, err
	}
	rows, err := q.ListQueue(ctx, store.ListQueueParams{
		ModelVersion: m.Version, Day: day, Bands: bands, Operator: op, ReviewStatus: status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]gen.QueueItem, 0, len(rows))
	for _, r := range rows {
		it, err := queueItem(r, day)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}

	out := gen.Queue{AsOfDay: int(day), Items: items, Meta: m.meta(), Mode: gen.QueueMode(gen.GetQueueParamsModeNormal)}
	high, elevated, low, pending, newHigh := int(c.High), int(c.Elevated), int(c.Low), int(c.PendingReview), int(c.NewHigh)
	out.Counts.High, out.Counts.Elevated, out.Counts.Low = &high, &elevated, &low
	out.Counts.PendingReview, out.Counts.NewHighSincePreviousWeek = &pending, &newHigh
	return gen.GetQueue200JSONResponse(out), nil
}

func (s *Server) blindQueue(ctx context.Context, m activeModel, day int32, op, status pgtype.Text) (gen.GetQueueResponseObject, error) {
	email, ok := auth.Email(ctx)
	if !ok {
		return nil, errors.New("no authenticated user")
	}
	rows, err := store.New(s.DB).ListBlindQueue(ctx, store.ListBlindQueueParams{
		ModelVersion: m.Version, Day: day, Reviewer: email, Operator: op, ReviewStatus: status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]gen.QueueItem, 0, len(rows))
	for _, r := range rows {
		it := baseItem(r.PlayerID, r.OperatorCode, r.FirstDay, r.LastActiveDay, day, r.LastOutcome)
		items = append(items, it)
	}
	return gen.GetQueue200JSONResponse(gen.Queue{
		AsOfDay: int(day), Items: items, Meta: m.meta(), Mode: gen.QueueMode(gen.GetQueueParamsModeBlind),
	}), nil
}

func baseItem(playerID, operatorCode string, firstDay, lastActiveDay, day int32, outcome pgtype.Text) gen.QueueItem {
	it := gen.QueueItem{
		PlayerId: playerID, OperatorCode: operatorCode, DaysObserved: int(day - firstDay),
		LastActiveDay: dayPtr(lastActiveDay), ReviewStatus: gen.QueueItemReviewStatusPending,
	}
	if outcome.Valid {
		o := gen.Outcome(outcome.String)
		it.LastOutcome = &o
		it.ReviewStatus = gen.QueueItemReviewStatusReviewed
	}
	return it
}

func queueItem(r store.ListQueueRow, day int32) (gen.QueueItem, error) {
	it := baseItem(r.PlayerID, r.OperatorCode, r.FirstDay, r.LastActiveDay, day, r.LastOutcome)
	it.Band = new(gen.Band(r.Band))
	it.Rank, it.RankOf = new(int(r.Rank)), new(int(r.QueueSize))
	it.Score = &r.Score
	it.FlaggedByRules = &r.Flagged
	var trend []*float32
	if err := json.Unmarshal(r.Trend, &trend); err != nil {
		return it, fmt.Errorf("decode trend: %w", err)
	}
	it.ScoreTrend = &trend
	if r.Reasons != nil {
		var reasons []gen.Reason
		if err := json.Unmarshal(r.Reasons, &reasons); err != nil {
			return it, fmt.Errorf("decode reasons: %w", err)
		}
		best := -1
		for i, rs := range reasons {
			if best < 0 || rs.Weight > reasons[best].Weight {
				best = i
			}
		}
		if best >= 0 {
			it.MainReason = &reasons[best].Text
		}
	}
	return it, nil
}
