-- name: InsertLiveScore :exec
INSERT INTO live_scores (player_id, last_event_order, score, reasons, model_version)
VALUES (@player_id, @last_event_order, @score, @reasons, @model_version);

-- name: BandCutoffs :one
WITH r AS (
    SELECT dr.score, dr.band
    FROM daily_ranks dr
    WHERE dr.model_version = @model_version AND dr.day = @day
)
SELECT (SELECT score FROM r WHERE band = 'high' ORDER BY score LIMIT 1) AS high_min,
       (SELECT score FROM r WHERE band = 'elevated' ORDER BY score LIMIT 1) AS elevated_min
WHERE EXISTS (SELECT 1 FROM r);
