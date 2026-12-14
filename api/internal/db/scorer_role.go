package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func SetScorerPassword(ctx context.Context, pool *pgxpool.Pool, password string) error {
	if password == "" {
		return nil
	}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, s := range []string{
			`SET LOCAL log_statement = 'none'`,
			`SET LOCAL log_min_error_statement = 'panic'`,
			`SET LOCAL log_min_duration_statement = -1`,
		} {
			if _, err := tx.Exec(ctx, s); err != nil {
				return fmt.Errorf("quiet log: %w", err)
			}
		}
		var stmt string
		if err := tx.QueryRow(ctx, `SELECT format('ALTER ROLE ante_scorer PASSWORD %L', $1::text)`, password).Scan(&stmt); err != nil {
			return fmt.Errorf("quote: %w", err)
		}
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("alter: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set scorer password: %w", err)
	}
	return nil
}
