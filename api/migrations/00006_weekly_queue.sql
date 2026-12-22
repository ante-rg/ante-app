-- +goose Up
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM reviews) THEN
        RAISE EXCEPTION 'reviews is not empty: their as_of_day would change meaning';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE daily_ranks;
DROP TABLE daily_scores;
TRUNCATE review_sample, rule_flags, sessions, daily_activity;
DELETE FROM players;
DELETE FROM models;

ALTER TABLE players
    ADD COLUMN first_day integer NOT NULL CHECK (first_day >= 0),
    ADD CONSTRAINT players_first_day_order CHECK (first_day <= last_day);
ALTER TABLE sessions RENAME COLUMN start_day TO day;

CREATE TABLE weekly_scores (
    model_version text    NOT NULL REFERENCES models (model_version) ON DELETE CASCADE,
    player_id     text    NOT NULL REFERENCES players (player_id) ON DELETE CASCADE,
    day           integer NOT NULL CHECK (day > 0 AND day % 7 = 0),
    score         real    NOT NULL CHECK (score BETWEEN 0 AND 1),
    reasons       jsonb   NOT NULL DEFAULT '[]',
    PRIMARY KEY (player_id, model_version, day)
);
CREATE TABLE weekly_ranks (
    model_version text    NOT NULL REFERENCES models (model_version) ON DELETE CASCADE,
    day           integer NOT NULL,
    player_id     text    NOT NULL REFERENCES players (player_id) ON DELETE CASCADE,
    operator_code text    NOT NULL REFERENCES operators (code),
    score         real    NOT NULL,
    rank          integer NOT NULL,
    queue_size    integer NOT NULL,
    band          text    NOT NULL CHECK (band IN ('high', 'elevated', 'low')),
    PRIMARY KEY (model_version, day, player_id)
);
CREATE INDEX weekly_ranks_player ON weekly_ranks (player_id, model_version, day);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM reviews) THEN
        RAISE EXCEPTION 'reviews is not empty: their as_of_day would change meaning';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE weekly_ranks;
DROP TABLE weekly_scores;
TRUNCATE review_sample, rule_flags, sessions, daily_activity;
DELETE FROM players;
DELETE FROM models;

ALTER TABLE sessions RENAME COLUMN day TO start_day;
ALTER TABLE players
    DROP CONSTRAINT players_first_day_order,
    DROP COLUMN first_day;

CREATE TABLE daily_scores (
    model_version text    NOT NULL REFERENCES models (model_version) ON DELETE CASCADE,
    player_id     text    NOT NULL REFERENCES players (player_id) ON DELETE CASCADE,
    day           integer NOT NULL CHECK (day >= 0),
    score         real CHECK (score IS NULL OR score BETWEEN 0 AND 1),
    reasons       jsonb   NOT NULL DEFAULT '[]',
    PRIMARY KEY (player_id, model_version, day)
);
CREATE TABLE daily_ranks (
    model_version text    NOT NULL REFERENCES models (model_version) ON DELETE CASCADE,
    day           integer NOT NULL CHECK (day >= 0),
    player_id     text    NOT NULL REFERENCES players (player_id) ON DELETE CASCADE,
    score         real,
    rank          integer,
    band          text    NOT NULL CHECK (band IN ('high', 'elevated', 'low', 'insufficient_data')),
    PRIMARY KEY (model_version, day, player_id)
);
CREATE INDEX daily_ranks_by_rank ON daily_ranks (model_version, day, rank);
CREATE INDEX daily_ranks_high ON daily_ranks (model_version, player_id, day) WHERE band = 'high';
