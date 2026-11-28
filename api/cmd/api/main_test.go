package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestApplyScorerPassword_EmptyWarnsOnce(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	if err := applyScorerPassword(context.Background(), nil, ""); err != nil {
		t.Fatal(err)
	}
	log := buf.String()
	if strings.Count(log, "level=WARN") != 1 || !strings.Contains(log, "SCORER_DB_PASSWORD") {
		t.Fatalf("log = %q", log)
	}
}
