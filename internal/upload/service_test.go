package upload

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"locodis/internal/config"
	"locodis/internal/domain"
	"locodis/internal/room"
	"locodis/internal/storage"
	"locodis/internal/ws"
)

func TestUploadLifecycleFinalizesFileOnLastChunk(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	storageLayer, err := storage.New(filepath.Join(root, "runtime"))
	if err != nil {
		t.Fatalf("storage init failed: %v", err)
	}

	cfg := config.Config{
		RoomTTL:         time.Minute,
		RoomExpiryGrace: time.Minute,
		LocalIP:         "192.168.1.10",
		TOTPPeriod:      30,
		TOTPSkew:        1,
	}

	hub := ws.NewHub()
	roomManager := room.NewManager(cfg, storageLayer, hub, slog.Default())
	t.Cleanup(roomManager.Close)

	roomRecord, _, _, err := roomManager.CreateRoom("host-key", "host-client")
	if err != nil {
		t.Fatalf("create room failed: %v", err)
	}

	service := NewService(storageLayer, roomManager, hub, slog.Default())
	record, err := service.InitUpload(roomRecord.ID, "hello.txt", 11, 5)
	if err != nil {
		t.Fatalf("init upload failed: %v", err)
	}

	if _, fileRecord, err := service.WriteChunk(roomRecord.ID, record.ID, 0, bytes.NewReader([]byte("hello")), 5); err != nil || fileRecord != nil {
		t.Fatalf("chunk 0 failed: %v", err)
	}
	if _, fileRecord, err := service.WriteChunk(roomRecord.ID, record.ID, 1, bytes.NewReader([]byte(" worl")), 5); err != nil || fileRecord != nil {
		t.Fatalf("chunk 1 failed: %v", err)
	}
	_, fileRecord, err := service.WriteChunk(roomRecord.ID, record.ID, 2, bytes.NewReader([]byte("d")), 1)
	if err != nil {
		t.Fatalf("chunk 2 failed: %v", err)
	}
	if fileRecord == nil {
		t.Fatal("expected finalized file on final chunk")
	}
	if fileRecord.Name != "hello.txt" {
		t.Fatalf("unexpected file name: %s", fileRecord.Name)
	}
	if fileRecord.Kind != domain.FileKindText {
		t.Fatalf("expected text kind, got %s", fileRecord.Kind)
	}

	files, err := storageLayer.ListFiles(roomRecord.ID)
	if err != nil {
		t.Fatalf("list files failed: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}

	content, err := os.ReadFile(fileRecord.StoragePath)
	if err != nil {
		t.Fatalf("read final file failed: %v", err)
	}
	if string(content) != "hello world" {
		t.Fatalf("unexpected file content: %q", string(content))
	}
}
