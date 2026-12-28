-- +goose Up
TRUNCATE review_sample;
ALTER TABLE review_sample
    ADD COLUMN as_of_day integer NOT NULL CHECK (as_of_day > 0 AND as_of_day % 7 = 0);
ALTER TABLE daily_activity
    DROP COLUMN night_sessions_n,
    DROP COLUMN end_balance_eur;
ALTER TABLE sessions DROP COLUMN is_night;

-- +goose Down
ALTER TABLE sessions ADD COLUMN is_night boolean NOT NULL DEFAULT false;
ALTER TABLE sessions ALTER COLUMN is_night DROP DEFAULT;
ALTER TABLE daily_activity
    ADD COLUMN night_sessions_n integer NOT NULL DEFAULT 0,
    ADD COLUMN end_balance_eur double precision;
ALTER TABLE daily_activity ALTER COLUMN night_sessions_n DROP DEFAULT;
ALTER TABLE review_sample DROP COLUMN as_of_day;
