package domain

import "time"

type RoomState string

const (
	RoomStateActive   RoomState = "ACTIVE"
	RoomStateExpiring RoomState = "EXPIRING"
	RoomStateDeleted  RoomState = "DELETED"
)

type FileKind string

const (
	FileKindBinary FileKind = "binary"
	FileKindText   FileKind = "text"
	FileKindJSON   FileKind = "json"
	FileKindCode   FileKind = "code"
	FileKindImage  FileKind = "image"
	FileKindAudio  FileKind = "audio"
	FileKindVideo  FileKind = "video"
)

type Room struct {
	ID                 string    `json:"id"`
	State              RoomState `json:"state"`
	Secret             string    `json:"-"`
	CreatedAt          time.Time `json:"created_at"`
	LastActivityAt     time.Time `json:"last_activity_at"`
	ExpiresAt          time.Time `json:"expires_at"`
	ExpiryStartedAt    time.Time `json:"expiry_started_at,omitempty"`
	ActiveConnections  int       `json:"active_connections"`
	ActiveTransfers    int       `json:"active_transfers"`
	WarnedExpiringSoon bool      `json:"-"`
}

type MemberRole string

const (
	MemberRoleHost  MemberRole = "HOST"
	MemberRoleGuest MemberRole = "GUEST"
)

type MemberStatus string

const (
	MemberStatusPending  MemberStatus = "PENDING"
	MemberStatusApproved MemberStatus = "APPROVED"
	MemberStatusRejected MemberStatus = "REJECTED"
)

type RoomMember struct {
	ID          string       `json:"id"`
	RoomID      string       `json:"room_id"`
	ClientID    string       `json:"client_id"`
	Label       string       `json:"label"`
	Role        MemberRole   `json:"role"`
	Status      MemberStatus `json:"status"`
	Connected   bool         `json:"connected"`
	RequestedAt time.Time    `json:"requested_at"`
	ApprovedAt  *time.Time   `json:"approved_at,omitempty"`
	LastSeenAt  time.Time    `json:"last_seen_at"`
}

type FileRecord struct {
	ID               string    `json:"id"`
	RoomID           string    `json:"room_id"`
	Name             string    `json:"name"`
	SizeBytes        int64     `json:"size_bytes"`
	MIMEType         string    `json:"mime_type"`
	Kind             FileKind  `json:"kind"`
	Ext              string    `json:"ext"`
	StoragePath      string    `json:"storage_path"`
	CreatedAt        time.Time `json:"created_at"`
	Sha256Hex        string    `json:"sha256_hex"`
	PendingDelete    bool      `json:"pending_delete"`
	ActiveStreamRefs int       `json:"active_stream_refs"`
}

type UploadStatus string

const (
	UploadStatusActive   UploadStatus = "ACTIVE"
	UploadStatusComplete UploadStatus = "COMPLETE"
)

type UploadRecord struct {
	ID             string       `json:"id"`
	RoomID         string       `json:"room_id"`
	FileID         string       `json:"file_id"`
	FileName       string       `json:"file_name"`
	SizeBytes      int64        `json:"size_bytes"`
	ChunkSizeBytes int64        `json:"chunk_size_bytes"`
	TotalChunks    int          `json:"total_chunks"`
	ReceivedChunks int          `json:"received_chunks"`
	ReceivedBitmap []bool       `json:"received_bitmap"`
	Status         UploadStatus `json:"status"`
	TempPath       string       `json:"temp_path"`
	ManifestPath   string       `json:"manifest_path"`
	CreatedAt      time.Time    `json:"created_at"`
	LastUpdatedAt  time.Time    `json:"last_updated_at"`
}

type Event struct {
	Type      string      `json:"type"`
	RoomID    string      `json:"room_id"`
	Timestamp time.Time   `json:"timestamp"`
	Payload   interface{} `json:"payload"`
}
