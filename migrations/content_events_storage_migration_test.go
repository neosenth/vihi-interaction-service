package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// timescaleForbidden are the tokens that must never reappear in this service's
// SQL: the target Postgres (Neon) has no timescaledb extension, so any of these
// would hard-fail the migrate job.
var timescaleForbidden = []string{
	"timescaledb",
	"create_hypertable",
	"hypertable",
	"time_bucket",
	"add_retention_policy",
	"add_compression_policy",
	"create_continuous_aggregate",
	"timescale/timescaledb",
}

func TestMigrationsAreTimescaleFree(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("os.ReadDir(.): %v", err)
	}

	checked := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		checked++
		sql := strings.ToLower(mustReadFile(t, entry.Name()))
		for _, token := range timescaleForbidden {
			if strings.Contains(sql, token) {
				t.Fatalf("%s must not reference %q (Neon has no timescaledb)", entry.Name(), token)
			}
		}
	}

	if checked == 0 {
		t.Fatalf("no migration files found to check")
	}
}

func TestContentEventsIsPlainPostgresTable(t *testing.T) {
	t.Parallel()

	sql := mustReadFile(t, "001_init_schema.up.sql")

	requiredSnippets := []string{
		"CREATE TABLE IF NOT EXISTS content_events (",
		"PRIMARY KEY (id, server_timestamp)",
		"CREATE INDEX idx_content_events_server_timestamp ON content_events(server_timestamp DESC)",
		"CREATE INDEX idx_content_events_content_id ON content_events(content_id, server_timestamp DESC)",
	}
	for _, snippet := range requiredSnippets {
		if !strings.Contains(sql, snippet) {
			t.Fatalf("expected 001_init_schema.up.sql to contain %q", snippet)
		}
	}

	// Native declarative partitioning was never used here and must not sneak in
	// as a hypertable replacement — content_events stays a plain table.
	forbiddenSnippets := []string{
		"content_events_default",
		"PARTITION OF content_events DEFAULT",
		") PARTITION BY RANGE (server_timestamp)",
	}
	for _, snippet := range forbiddenSnippets {
		if strings.Contains(sql, snippet) {
			t.Fatalf("expected migration to avoid fallback snippet %q", snippet)
		}
	}
}

func TestGuestFunnelEventsIsPlainPostgresTable(t *testing.T) {
	t.Parallel()

	sql := mustReadFile(t, "002_guest_funnel.up.sql")

	requiredSnippets := []string{
		"CREATE TABLE IF NOT EXISTS guest_funnel_events (",
		"PRIMARY KEY (id, server_timestamp)",
		"CREATE INDEX IF NOT EXISTS idx_guest_funnel_events_server_timestamp",
	}
	for _, snippet := range requiredSnippets {
		if !strings.Contains(sql, snippet) {
			t.Fatalf("expected 002_guest_funnel.up.sql to contain %q", snippet)
		}
	}
}

func TestREADMEDoesNotAdvertiseTimescale(t *testing.T) {
	t.Parallel()

	readme := strings.ToLower(mustReadFile(t, filepath.Join("..", "README.md")))
	for _, token := range timescaleForbidden {
		if strings.Contains(readme, token) {
			t.Fatalf("README should not advertise %q", token)
		}
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile(%s): %v", path, err)
	}
	return string(payload)
}
