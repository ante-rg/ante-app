-- +goose Up
CREATE TABLE live_scores (
    player_id        text        NOT NULL,
    scored_at        timestamptz NOT NULL DEFAULT now(),
    last_event_order bigint      NOT NULL,
    score            real        CHECK (score IS NULL OR score BETWEEN 0 AND 1),
    reasons          jsonb       NOT NULL,
    model_version    text        NOT NULL
);
CREATE INDEX live_scores_player ON live_scores (player_id, scored_at);

-- +goose StatementBegin
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ante_scorer') THEN
        CREATE ROLE ante_scorer LOGIN;
    END IF;
END $$;
-- +goose StatementEnd
GRANT SELECT ON events TO ante_scorer;

-- +goose Down
REVOKE ALL ON events FROM ante_scorer;
DROP TABLE live_scores;
DROP ROLE IF EXISTS ante_scorer;
