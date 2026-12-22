-- name: InsertLiveScore :exec
INSERT INTO live_scores (player_id, last_event_order, score, reasons, model_version)
VALUES (@player_id, @last_event_order, @score, @reasons, @model_version);

-- name: BandCutoffs :one
WITH r AS (
    SELECT wr.score, wr.band
    FROM weekly_ranks wr
    WHERE wr.model_version = @model_version AND wr.day = @day AND wr.operator_code = @operator_code
),
high AS (SELECT score FROM r WHERE band = 'high' ORDER BY score LIMIT 1),
elevated AS (SELECT score FROM r WHERE band = 'elevated' ORDER BY score LIMIT 1)
SELECT high.score AS high_min, elevated.score AS elevated_min
FROM (SELECT count(*) AS n FROM r) c
LEFT JOIN high ON true
LEFT JOIN elevated ON true
WHERE c.n > 0;
