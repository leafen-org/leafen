package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenMakesTheFileAndUpgradesItOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	version, err := store.Version(ctx)
	if err != nil || version != Newest() {
		t.Fatalf("Version = %d, %v", version, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("opening an upgraded file again: %v", err)
	}
	defer again.Close()
	var applied int
	if err := again.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM messenger_schema`).Scan(&applied); err != nil || applied != len(steps) {
		t.Fatalf("steps recorded = %d, %v", applied, err)
	}
}

func TestFileVersionReadsAFileWithoutStepsAsZero(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if version, err := FileVersion(ctx, db); err != nil || version != 0 {
		t.Fatalf("FileVersion of an empty file = %d, %v", version, err)
	}
}
