-- name: InsertReview :one
INSERT INTO reviews (player_id, as_of_day, outcome, note, reviewer, blind, model_version)
VALUES (@player_id, @as_of_day, @outcome, sqlc.narg(note), @reviewer, @blind, @model_version)
RETURNING *;

-- name: ListPlayerReviews :many
SELECT * FROM reviews WHERE player_id = @player_id AND as_of_day <= @day
  AND (sqlc.narg(blind_reviewer)::text IS NULL OR (blind AND reviewer = sqlc.narg(blind_reviewer)::text))
ORDER BY id DESC;

-- name: HasHistoryBefore :one
SELECT EXISTS (SELECT 1 FROM players WHERE player_id = @player_id AND first_day < @day) AS has_history;
