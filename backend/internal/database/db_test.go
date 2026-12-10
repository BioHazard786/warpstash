package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func setupTestDB(t *testing.T) *DB {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_warpstash.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
	})
	return db
}

func TestDBFileLifecycle(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Second)
	file := &FileRecord{
		ID:           "test1234",
		OriginalName: "test.txt",
		Extension:    ".txt",
		SizeBytes:    1024,
		MimeType:     "text/plain",
		SHA256Hash:   "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		StoragePath:  "te/st/test1234.dat",
		DeleteToken:  "token1234567890abcdef1234567890abcdef",
		UploaderIP:   "127.0.0.1",
		IsBurnOnRead: false,
		CreatedAt:    now,
		ExpiresAt:    now.Add(24 * time.Hour),
	}

	// 1. Insert
	if err := db.InsertFile(ctx, file); err != nil {
		t.Fatalf("failed to insert file: %v", err)
	}

	// 2. Retrieve
	retrieved, err := db.GetFile(ctx, "test1234")
	if err != nil {
		t.Fatalf("failed to get file: %v", err)
	}
	if retrieved.OriginalName != file.OriginalName {
		t.Errorf("expected name %s, got %s", file.OriginalName, retrieved.OriginalName)
	}

	// 3. Increment download count
	if err := db.IncrementDownloadCount(ctx, "test1234"); err != nil {
		t.Fatalf("failed to increment download count: %v", err)
	}
	retrieved, _ = db.GetFile(ctx, "test1234")
	if retrieved.DownloadCount != 1 {
		t.Errorf("expected download count 1, got %d", retrieved.DownloadCount)
	}

	// 4. Soft delete by token
	deleted, err := db.SoftDeleteByToken(ctx, file.DeleteToken)
	if err != nil {
		t.Fatalf("failed to soft delete by token: %v", err)
	}
	if deleted.ID != file.ID {
		t.Errorf("expected deleted id %s, got %s", file.ID, deleted.ID)
	}

	// 5. Subsequent GetFile should return ErrNoRows
	_, err = db.GetFile(ctx, "test1234")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected ErrNoRows after deletion, got %v", err)
	}
}

func TestDBAtomicBurnOnRead(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Second)
	burnFile := &FileRecord{
		ID:           "burn1234",
		OriginalName: "secret.key",
		Extension:    ".key",
		SizeBytes:    256,
		MimeType:     "application/octet-stream",
		SHA256Hash:   "hash123",
		StoragePath:  "bu/rn/burn1234.dat",
		DeleteToken:  "token_burn",
		UploaderIP:   "127.0.0.1",
		IsBurnOnRead: true,
		CreatedAt:    now,
		ExpiresAt:    now.Add(1 * time.Hour),
	}

	if err := db.InsertFile(ctx, burnFile); err != nil {
		t.Fatalf("failed to insert burn file: %v", err)
	}

	// First claim: should succeed
	claimed, err := db.AtomicClaimBurnFile(ctx, "burn1234")
	if err != nil {
		t.Fatalf("first claim failed: %v", err)
	}
	if claimed.DownloadCount != 1 {
		t.Errorf("expected download count 1, got %d", claimed.DownloadCount)
	}
	if claimed.DeletedAt == nil {
		t.Errorf("expected deleted_at to be set")
	}

	// Second claim: must fail with sql.ErrNoRows (already consumed/burned!)
	_, err = db.AtomicClaimBurnFile(ctx, "burn1234")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected second claim to return ErrNoRows, got %v", err)
	}

	// GetFile must also fail (it's marked deleted)
	_, err = db.GetFile(ctx, "burn1234")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected GetFile to return ErrNoRows, got %v", err)
	}
}

func TestDBDownloadLimit(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	insert := func(id string, max int64) {
		t.Helper()
		if err := db.InsertFile(ctx, &FileRecord{
			ID: id, DeleteToken: "token_" + id, IsBurnOnRead: true, MaxDownloads: max,
			CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}

	insert("three", 3)
	for i := int64(1); i <= 3; i++ {
		f, err := db.AtomicClaimBurnFile(ctx, "three")
		if err != nil {
			t.Fatalf("claim %d: %v", i, err)
		}
		if f.DownloadCount != i || (f.DeletedAt != nil) != (i == 3) {
			t.Errorf("claim %d: count %d, deleted %v", i, f.DownloadCount, f.DeletedAt)
		}
	}
	if _, err := db.AtomicClaimBurnFile(ctx, "three"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("4th claim: %v", err)
	}

	stats, err := db.GetStatsByDeleteTokens(ctx, []string{"token_three", "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	if want := (FileStats{Downloads: 3, MaxDownloads: 3, Gone: true}); len(stats) != 1 || stats["three"] != want {
		t.Errorf("stats: %+v", stats)
	}

	if burned, _ := db.IsBurnedFile(ctx, "three"); !burned {
		t.Error("used-up file should count as burned")
	}
	// Deleted by its uploader with downloads left: gone, but not burned.
	insert("partial", 3)
	if _, err := db.AtomicClaimBurnFile(ctx, "partial"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SoftDeleteByToken(ctx, "token_partial"); err != nil {
		t.Fatal(err)
	}
	if burned, _ := db.IsBurnedFile(ctx, "partial"); burned {
		t.Error("partly used, deleted file should not count as burned")
	}

	// A burn row from before the column existed is backfilled on the next start.
	insert("legacy", 0)
	if _, err := db.ExecContext(ctx, `UPDATE files SET max_downloads = 0 WHERE id = 'legacy'`); err != nil {
		t.Fatal(err)
	}
	if err := db.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if f, err := db.AtomicClaimBurnFile(ctx, "legacy"); err != nil || f.DeletedAt == nil {
		t.Errorf("legacy claim: %v", err)
	}
}
