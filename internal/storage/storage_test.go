package storage

import (
	"os"
	"path/filepath"
	"testing"

	"locodis/internal/domain"
)

func TestPendingDeleteWaitsForActiveStreamRefs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := New(filepath.Join(root, "runtime"))
	if err != nil {
		t.Fatalf("storage init failed: %v", err)
	}
	if err := store.CreateRoom("room-1"); err != nil {
		t.Fatalf("create room failed: %v", err)
	}

	filePath := filepath.Join(store.root, "room-1", "files", "file-1_demo.txt")
	if err := os.WriteFile(filePath, []byte("demo"), 0o644); err != nil {
		t.Fatalf("seed file failed: %v", err)
	}
	if err := store.UpdateFile("room-1", &domain.FileRecord{
		ID:               "file-1",
		RoomID:           "room-1",
		Name:             "demo.txt",
		StoragePath:      filePath,
		MIMEType:         "text/plain",
		Kind:             domain.FileKindText,
		ActiveStreamRefs: 1,
	}); err != nil {
		t.Fatalf("update file failed: %v", err)
	}

	if err := store.DeleteFile("room-1", "file-1"); err != nil {
		t.Fatalf("delete file failed: %v", err)
	}
	record, err := store.GetFile("room-1", "file-1")
	if err != nil {
		t.Fatalf("get file after pending delete failed: %v", err)
	}
	if !record.PendingDelete {
		t.Fatal("expected file to be pending delete")
	}

	if _, err := store.DecrementStreamRef("room-1", "file-1"); err != nil {
		t.Fatalf("decrement stream ref failed: %v", err)
	}
	if err := store.TryFinalizePendingDelete("room-1", "file-1"); err != nil {
		t.Fatalf("finalize pending delete failed: %v", err)
	}
	if _, err := store.GetFile("room-1", "file-1"); err == nil {
		t.Fatal("expected file record to be removed after finalize")
	}
}
