package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContentEventsStorageMigrationRequiresTimescaleWithoutFallback(t *testing.T) {
	path := filepath.Join("003_content_events_storage.up.sql")
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile(%s): %v", path, err)
	}

	sql := string(payload)
	requiredSnippets := []string{
		`RAISE EXCEPTION 'timescaledb extension is required before running migration 003_content_events_storage'`,
		`SELECT create_hypertable(`,
		`DROP TABLE IF EXISTS content_events CASCADE;`,
	}
	for _, snippet := range requiredSnippets {
		if !strings.Contains(sql, snippet) {
			t.Fatalf("expected migration to contain %q", snippet)
		}
	}

	forbiddenSnippets := []string{
		`content_events_default`,
		`PARTITION OF content_events DEFAULT`,
		`) PARTITION BY RANGE (server_timestamp)`,
		`ELSE`,
	}
	for _, snippet := range forbiddenSnippets {
		if strings.Contains(sql, snippet) {
			t.Fatalf("expected migration to avoid fallback snippet %q", snippet)
		}
	}
}
