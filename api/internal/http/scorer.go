package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ante-rg/ante-app/api/internal/gen"
)

const maxScoreBody = 1 << 20

const defaultScorerTimeout = 5 * time.Second

var scoreClient = &http.Client{}

type scoreResult struct {
	Score        *float64
	Reasons      []gen.Reason
	ModelVersion string
	LastEvent    int64
}

type scoreError struct{ kind string }

func (e *scoreError) Error() string { return "scorer call failed: " + e.kind }

func (s *Server) score(ctx context.Context, operator, player string) (scoreResult, error) {
	timeout := s.ScorerTimeout
	if timeout == 0 {
		timeout = defaultScorerTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	body, _ := json.Marshal(map[string]string{"operator_code": operator, "player_id": player})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.ScorerURL+"/score", bytes.NewReader(body))
	if err != nil {
		return scoreResult{}, &scoreError{"transport"}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := scoreClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return scoreResult{}, &scoreError{"timeout"}
		}
		return scoreResult{}, &scoreError{"transport"}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return scoreResult{}, &scoreError{fmt.Sprintf("status %d", resp.StatusCode)}
	}
	var out struct {
		Score        json.RawMessage `json:"score"`
		Reasons      *[]gen.Reason   `json:"reasons"`
		ModelVersion string          `json:"model_version"`
		LastEvent    *int64          `json:"last_event_order"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxScoreBody)).Decode(&out); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return scoreResult{}, &scoreError{"timeout"}
		}
		return scoreResult{}, &scoreError{"decode"}
	}
	var score *float64
	if out.Score == nil || json.Unmarshal(out.Score, &score) != nil {
		return scoreResult{}, &scoreError{"decode"}
	}
	if out.Reasons == nil || out.ModelVersion == "" || out.LastEvent == nil || (score != nil && (*score < 0 || *score > 1)) {
		return scoreResult{}, &scoreError{"decode"}
	}
	return scoreResult{Score: score, Reasons: *out.Reasons, ModelVersion: out.ModelVersion, LastEvent: *out.LastEvent}, nil
}

func band(score, high, elevated *float64) *gen.Band {
	b := gen.Low
	switch {
	case score == nil:
		b = gen.InsufficientData
	case high != nil && float64(float32(*score)) >= *high:
		b = gen.High
	case elevated != nil && float64(float32(*score)) >= *elevated:
		b = gen.Elevated
	}
	return &b
}
