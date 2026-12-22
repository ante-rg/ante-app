-- name: FillWeeklyRanks :execrows
WITH ranked AS (
    SELECT s.model_version, s.day, s.player_id, p.operator_code, s.score,
           row_number() OVER (PARTITION BY p.operator_code, s.day
               ORDER BY s.score DESC, md5(s.player_id || ':' || s.day), s.player_id) AS rank,
           count(*) OVER (PARTITION BY p.operator_code, s.day) AS n
    FROM weekly_scores s JOIN players p ON p.player_id = s.player_id
    WHERE s.model_version = @model_version::text
)
INSERT INTO weekly_ranks (model_version, day, player_id, operator_code, score, rank, queue_size, band)
SELECT model_version, day, player_id, operator_code, score, rank::integer, n::integer,
       CASE WHEN rank <= ceil(n * 0.05) AND score > 0 THEN 'high'
            WHEN rank <= ceil(n * 0.2) AND score > 0 THEN 'elevated'
            ELSE 'low' END
FROM ranked;
