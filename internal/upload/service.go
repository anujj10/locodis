package upload

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"locodis/internal/domain"
	"locodis/internal/room"
	"locodis/internal/storage"
	"locodis/internal/ws"
)

var ErrChunkAlreadyReceived = errors.New("chunk already received")
var ErrChunkOutOfRange = errors.New("chunk out of range")
var ErrUploadClosed = errors.New("upload is not active")

type activeUpload struct {
	record *domain.UploadRecord
	file   *os.File
	mu     sync.Mutex
}

type Service struct {
	storage *storage.Storage
	rooms   *room.Manager
	hub     *ws.Hub
	logger  *slog.Logger

	mu      sync.RWMutex
	uploads map[string]*activeUpload
}

func NewService(storageLayer *storage.Storage, roomManager *room.Manager, hub *ws.Hub, logger *slog.Logger) *Service {
	return &Service{
		storage: storageLayer,
		rooms:   roomManager,
		hub:     hub,
		logger:  logger,
		uploads: make(map[string]*activeUpload),
	}
}

func (s *Service) InitUpload(roomID, fileName string, sizeBytes, chunkSizeBytes int64) (*domain.UploadRecord, error) {
	if err := s.rooms.AllowNewUpload(roomID); err != nil {
		return nil, err
	}
	if sizeBytes <= 0 || chunkSizeBytes <= 0 {
		return nil, errors.New("size and chunk size must be positive")
	}

	totalChunks := int((sizeBytes + chunkSizeBytes - 1) / chunkSizeBytes)
	record, file, err := s.storage.CreateUpload(roomID, fileName, sizeBytes, chunkSizeBytes, totalChunks)
	if err != nil {
		return nil, err
	}
	if err := s.rooms.RegisterUpload(roomID, record.ID); err != nil {
		file.Close()
		return nil, err
	}

	s.mu.Lock()
	s.uploads[record.ID] = &activeUpload{record: record, file: file}
	s.mu.Unlock()

	return record, nil
}

func (s *Service) WriteChunk(roomID, uploadID string, chunkIndex int, reader io.Reader, contentLength int64) (*domain.UploadRecord, *domain.FileRecord, error) {
	s.mu.RLock()
	active, ok := s.uploads[uploadID]
	s.mu.RUnlock()
	if !ok {
		return nil, nil, storage.ErrUploadNotFound
	}

	active.mu.Lock()
	defer active.mu.Unlock()

	record := active.record
	if record.RoomID != roomID {
		return nil, nil, storage.ErrUploadNotFound
	}
	if record.Status != domain.UploadStatusActive {
		return nil, nil, ErrUploadClosed
	}
	if chunkIndex < 0 || chunkIndex >= record.TotalChunks {
		return nil, nil, ErrChunkOutOfRange
	}
	if record.ReceivedBitmap[chunkIndex] {
		return nil, nil, ErrChunkAlreadyReceived
	}

	offset := int64(chunkIndex) * record.ChunkSizeBytes
	expectedBytes := record.ChunkSizeBytes
	if chunkIndex == record.TotalChunks-1 {
		expectedBytes = record.SizeBytes - offset
	}
	if contentLength >= 0 && contentLength != expectedBytes {
		return nil, nil, fmt.Errorf("chunk length mismatch: expected %d got %d", expectedBytes, contentLength)
	}

	written, err := io.CopyN(io.NewOffsetWriter(active.file, offset), reader, expectedBytes)
	if err != nil {
		return nil, nil, err
	}
	if written != expectedBytes {
		return nil, nil, fmt.Errorf("short chunk write: expected %d got %d", expectedBytes, written)
	}

	record.ReceivedBitmap[chunkIndex] = true
	record.ReceivedChunks++
	record.LastUpdatedAt = time.Now().UTC()
	if err := s.storage.SaveUploadManifest(record); err != nil {
		return nil, nil, err
	}

	_ = s.rooms.MarkActivity(roomID)
	s.hub.Broadcast(roomID, "UPLOAD_PROGRESS", map[string]interface{}{
		"upload_id":        record.ID,
		"file_name":        record.FileName,
		"received_chunks":  record.ReceivedChunks,
		"total_chunks":     record.TotalChunks,
		"received_percent": float64(record.ReceivedChunks) / float64(record.TotalChunks),
	})

	if record.ReceivedChunks != record.TotalChunks {
		return record, nil, nil
	}
	fileRecord, err := s.completeLocked(active)
	if err != nil {
		return nil, nil, err
	}
	return record, fileRecord, nil
}

func (s *Service) completeLocked(active *activeUpload) (*domain.FileRecord, error) {
	record := active.record
	record.Status = domain.UploadStatusComplete

	if err := active.file.Sync(); err != nil {
		return nil, err
	}
	if err := active.file.Close(); err != nil {
		return nil, err
	}

	fileRecord, err := s.storage.FinalizeUpload(record)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	delete(s.uploads, record.ID)
	s.mu.Unlock()

	s.rooms.FinishUpload(record.RoomID, record.ID)
	s.hub.Broadcast(record.RoomID, "FILE_UPLOADED", fileRecord)
	return fileRecord, nil
}
