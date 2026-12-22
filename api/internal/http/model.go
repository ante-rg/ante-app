package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ante-rg/ante-app/api/internal/gen"
	"github.com/ante-rg/ante-app/api/internal/store"
)

var (
	errNoActiveModel = errors.New("no active model")
	errNoRanks       = errors.New("no ranks for the active model")
)

type card struct {
	DayZero           time.Time
	DefaultDay        *int32
	DatasetVersion    *string
	FeatureSetVersion *string
}

type activeModel struct {
	Version string
	Card    card
	MinDay  int32
	MaxDay  int32
}

func parseCard(raw []byte) (card, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return card{}, err
	}
	zero, _ := m["day_zero"].(string)
	dayZero, err := time.Parse(time.DateOnly, zero)
	if err != nil {
		return card{}, errors.New("day_zero is missing or not a date")
	}
	c := card{DayZero: dayZero}
	if f, ok := m["default_day"].(float64); ok && math.Abs(f) < 1e9 {
		d := int32(f)
		c.DefaultDay = &d
	}
	if v, ok := m["dataset_version"].(string); ok {
		c.DatasetVersion = &v
	}
	if v, ok := m["feature_set_version"].(string); ok {
		c.FeatureSetVersion = &v
	}
	return c, nil
}

func (s *Server) loadActive(ctx context.Context) (activeModel, error) {
	q := store.New(s.DB)
	row, err := q.GetActiveModel(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return activeModel{}, errNoActiveModel
	}
	if err != nil {
		return activeModel{}, err
	}
	c, err := parseCard(row.Card)
	if err != nil {
		return activeModel{}, fmt.Errorf("parse model card: %w", err)
	}
	r, err := q.GetRankRange(ctx, row.ModelVersion)
	if err != nil {
		return activeModel{}, err
	}
	if !r.HasRanks {
		return activeModel{}, errNoRanks
	}
	return activeModel{Version: row.ModelVersion, Card: c, MinDay: r.MinDay, MaxDay: r.MaxDay}, nil
}

func (m activeModel) defaultDay() int32 {
	if m.Card.DefaultDay == nil {
		return m.MaxDay
	}
	return min(max(*m.Card.DefaultDay, m.MinDay), m.MaxDay)
}

func (m activeModel) dayFor(asOf *int) (int32, error) {
	if asOf == nil {
		return m.defaultDay(), nil
	}
	if *asOf < int(m.MinDay) || *asOf > int(m.MaxDay) || *asOf%7 != 0 {
		return 0, fmt.Errorf("as_of_day must be a Monday: divisible by 7, from %d to %d", m.MinDay, m.MaxDay)
	}
	return int32(*asOf), nil
}

func (m activeModel) meta() gen.Meta {
	return gen.Meta{
		ModelVersion:      m.Version,
		DatasetVersion:    m.Card.DatasetVersion,
		FeatureSetVersion: m.Card.FeatureSetVersion,
	}
}

func noActiveModel() gen.Error {
	return gen.Error{Code: "no_active_model", Message: "No model is active"}
}

func noRanks() gen.Error {
	return gen.Error{Code: "no_ranks", Message: "Ranks missing for the active model: re-run the loader"}
}
