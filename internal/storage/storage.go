package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"locodis/internal/domain"
)

var ErrRoomNotFound = errors.New("room not found")
var ErrFileNotFound = errors.New("file not found")
var ErrUploadNotFound = errors.New("upload not found")

type roomIndex struct {
	Files map[string]*domain.FileRecord `json:"files"`
}

type Storage struct {
	root string
	mu   sync.RWMutex
}

func New(root string) (*Storage, error) {
	if err := os.RemoveAll(root); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	return &Storage{root: root}, nil
}

func (s *Storage) Close() error {
	return os.RemoveAll(s.root)
}

func (s *Storage) CreateRoom(roomID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, sub := range []string{"files", "uploads"} {
		if err := os.MkdirAll(filepath.Join(s.root, roomID, sub), 0o755); err != nil {
			return err
		}
	}
	return s.writeIndexLocked(roomID, &roomIndex{Files: map[string]*domain.FileRecord{}})
}

func (s *Storage) DeleteRoom(roomID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.RemoveAll(filepath.Join(s.root, roomID))
}

func (s *Storage) CreateUpload(roomID, fileName string, sizeBytes, chunkSizeBytes int64, totalChunks int) (*domain.UploadRecord, *os.File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	uploadID := uuid.NewString()
	fileID := uuid.NewString()
	tempPath := filepath.Join(s.root, roomID, "uploads", uploadID+".part")
	manifestPath := filepath.Join(s.root, roomID, "uploads", uploadID+".json")

	file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, nil, err
	}
	if err := file.Truncate(sizeBytes); err != nil {
		file.Close()
		return nil, nil, err
	}

	record := &domain.UploadRecord{
		ID:             uploadID,
		RoomID:         roomID,
		FileID:         fileID,
		FileName:       fileName,
		SizeBytes:      sizeBytes,
		ChunkSizeBytes: chunkSizeBytes,
		TotalChunks:    totalChunks,
		ReceivedBitmap: make([]bool, totalChunks),
		Status:         domain.UploadStatusActive,
		TempPath:       tempPath,
		ManifestPath:   manifestPath,
		CreatedAt:      time.Now().UTC(),
		LastUpdatedAt:  time.Now().UTC(),
	}
	if err := s.writeJSONLocked(manifestPath, record); err != nil {
		file.Close()
		return nil, nil, err
	}
	return record, file, nil
}

func (s *Storage) SaveUploadManifest(record *domain.UploadRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSONLocked(record.ManifestPath, record)
}

func (s *Storage) FinalizeUpload(record *domain.UploadRecord) (*domain.FileRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	finalPath := filepath.Join(s.root, record.RoomID, "files", record.FileID+"_"+filepath.Base(record.FileName))
	if err := os.Rename(record.TempPath, finalPath); err != nil {
		return nil, err
	}

	mimeType, kind, ext, hashHex, err := inspectFile(finalPath, record.FileName)
	if err != nil {
		return nil, err
	}

	index, err := s.readIndexLocked(record.RoomID)
	if err != nil {
		return nil, err
	}
	fileRecord := &domain.FileRecord{
		ID:          record.FileID,
		RoomID:      record.RoomID,
		Name:        record.FileName,
		SizeBytes:   record.SizeBytes,
		MIMEType:    mimeType,
		Kind:        kind,
		Ext:         ext,
		StoragePath: finalPath,
		CreatedAt:   time.Now().UTC(),
		Sha256Hex:   hashHex,
	}
	index.Files[fileRecord.ID] = fileRecord
	if err := s.writeIndexLocked(record.RoomID, index); err != nil {
		return nil, err
	}

	record.Status = domain.UploadStatusComplete
	record.LastUpdatedAt = time.Now().UTC()
	if err := s.writeJSONLocked(record.ManifestPath, record); err != nil {
		return nil, err
	}
	_ = os.Remove(record.ManifestPath)
	return fileRecord, nil
}

func (s *Storage) ListFiles(roomID string) ([]domain.FileRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	index, err := s.readIndexLocked(roomID)
	if err != nil {
		return nil, err
	}
	files := make([]domain.FileRecord, 0, len(index.Files))
	for _, file := range index.Files {
		files = append(files, *file)
	}
	return files, nil
}

func (s *Storage) GetFile(roomID, fileID string) (*domain.FileRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	index, err := s.readIndexLocked(roomID)
	if err != nil {
		return nil, err
	}
	file, ok := index.Files[fileID]
	if !ok {
		return nil, ErrFileNotFound
	}
	clone := *file
	return &clone, nil
}

func (s *Storage) UpdateFile(roomID string, file *domain.FileRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked(roomID)
	if err != nil {
		return err
	}
	index.Files[file.ID] = file
	return s.writeIndexLocked(roomID, index)
}

func (s *Storage) IncrementStreamRef(roomID, fileID string) (*domain.FileRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked(roomID)
	if err != nil {
		return nil, err
	}
	file, ok := index.Files[fileID]
	if !ok {
		return nil, ErrFileNotFound
	}
	file.ActiveStreamRefs++
	if err := s.writeIndexLocked(roomID, index); err != nil {
		return nil, err
	}
	clone := *file
	return &clone, nil
}

func (s *Storage) DecrementStreamRef(roomID, fileID string) (*domain.FileRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked(roomID)
	if err != nil {
		return nil, err
	}
	file, ok := index.Files[fileID]
	if !ok {
		return nil, ErrFileNotFound
	}
	if file.ActiveStreamRefs > 0 {
		file.ActiveStreamRefs--
	}
	if err := s.writeIndexLocked(roomID, index); err != nil {
		return nil, err
	}
	clone := *file
	return &clone, nil
}

func (s *Storage) DeleteFile(roomID, fileID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked(roomID)
	if err != nil {
		return err
	}
	file, ok := index.Files[fileID]
	if !ok {
		return ErrFileNotFound
	}
	if file.ActiveStreamRefs > 0 {
		file.PendingDelete = true
		index.Files[fileID] = file
		return s.writeIndexLocked(roomID, index)
	}
	delete(index.Files, fileID)
	if err := s.writeIndexLocked(roomID, index); err != nil {
		return err
	}
	return os.Remove(file.StoragePath)
}

func (s *Storage) TryFinalizePendingDelete(roomID, fileID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked(roomID)
	if err != nil {
		return err
	}
	file, ok := index.Files[fileID]
	if !ok || !file.PendingDelete || file.ActiveStreamRefs > 0 {
		return nil
	}
	delete(index.Files, fileID)
	if err := s.writeIndexLocked(roomID, index); err != nil {
		return err
	}
	return os.Remove(file.StoragePath)
}

func (s *Storage) OpenFile(path string) (*os.File, error) {
	return os.Open(path)
}

func (s *Storage) writeIndexLocked(roomID string, index *roomIndex) error {
	return s.writeJSONLocked(filepath.Join(s.root, roomID, "index.json"), index)
}

func (s *Storage) readIndexLocked(roomID string) (*roomIndex, error) {
	var index roomIndex
	if err := s.readJSONLocked(filepath.Join(s.root, roomID, "index.json"), &index); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}
	if index.Files == nil {
		index.Files = map[string]*domain.FileRecord{}
	}
	return &index, nil
}

func (s *Storage) writeJSONLocked(path string, value interface{}) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (s *Storage) readJSONLocked(path string, dest interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func inspectFile(path string, originalName string) (string, domain.FileKind, string, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", "", "", "", err
	}
	defer file.Close()

	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	mimeType := http.DetectContentType(head[:n])
	if extMime := mime.TypeByExtension(strings.ToLower(filepath.Ext(originalName))); extMime != "" {
		mimeType = extMime
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", "", "", "", err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", "", "", "", err
	}

	ext := strings.ToLower(filepath.Ext(originalName))
	return mimeType, classifyKind(mimeType, ext), ext, hex.EncodeToString(hash.Sum(nil)), nil
}

func classifyKind(mimeType, ext string) domain.FileKind {
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return domain.FileKindImage
	case strings.HasPrefix(mimeType, "audio/"):
		return domain.FileKindAudio
	case strings.HasPrefix(mimeType, "video/"):
		return domain.FileKindVideo
	case mimeType == "application/json" || ext == ".json":
		return domain.FileKindJSON
	case isCodeExtension(ext):
		return domain.FileKindCode
	case strings.HasPrefix(mimeType, "text/"):
		return domain.FileKindText
	default:
		return domain.FileKindBinary
	}
}

func isCodeExtension(ext string) bool {
	switch ext {
	case ".go", ".js", ".ts", ".tsx", ".jsx", ".py", ".java", ".c", ".cc", ".cpp", ".cs", ".rs", ".php", ".rb", ".swift", ".kt", ".scala", ".sh", ".yaml", ".yml", ".toml", ".xml", ".html", ".css", ".sql":
		return true
	default:
		return false
	}
}
