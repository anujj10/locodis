package room

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"locodis/internal/config"
	"locodis/internal/domain"
	"locodis/internal/storage"
	"locodis/internal/ws"
)

var ErrRoomExpired = errors.New("room is expiring")
var ErrJoinRejected = errors.New("room cannot accept new joins")
var ErrRoomMissing = errors.New("room not found")
var ErrMemberNotFound = errors.New("member not found")
var ErrApprovalRequired = errors.New("waiting for host approval")
var ErrNotHost = errors.New("host access required")
var ErrCannotRemoveHost = errors.New("host cannot be removed")

type runtimeRoom struct {
	Room          domain.Room
	HostKey       string
	mu            sync.Mutex
	activeUploads map[string]struct{}
	activeStreams map[string]int
	members       map[string]*domain.RoomMember
}

type Manager struct {
	cfg     config.Config
	storage *storage.Storage
	hub     *ws.Hub
	logger  *slog.Logger

	mu        sync.RWMutex
	rooms     map[string]*runtimeRoom
	hostRooms map[string]string
	tokenRooms map[string]string
	ctx       context.Context
	cancel    context.CancelFunc
}

func NewManager(cfg config.Config, storageLayer *storage.Storage, hub *ws.Hub, logger *slog.Logger) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		cfg:       cfg,
		storage:   storageLayer,
		hub:       hub,
		logger:    logger,
		rooms:     make(map[string]*runtimeRoom),
		hostRooms: make(map[string]string),
		tokenRooms: make(map[string]string),
		ctx:       ctx,
		cancel:    cancel,
	}
	go m.reaper()
	return m
}

func (m *Manager) Close() {
	m.cancel()
}

func (m *Manager) CreateRoom(hostKey, hostClientID string) (*domain.Room, *domain.RoomMember, map[string]string, error) {
	m.mu.RLock()
	existingRoomID, exists := m.hostRooms[hostKey]
	m.mu.RUnlock()
	if hostKey != "" && exists {
		if _, err := m.GetRoom(existingRoomID); err == nil {
			return nil, nil, nil, errors.New("host already has an active room")
		}
	}

	roomID, err := m.generateRoomCode()
	if err != nil {
		return nil, nil, nil, err
	}
	secret, err := generateSecret()
	if err != nil {
		return nil, nil, nil, err
	}
	now := time.Now().UTC()
	hostMember := &domain.RoomMember{
		ID:          uuid.NewString(),
		RoomID:      roomID,
		ClientID:    hostClientID,
		Label:       "Host",
		Role:        domain.MemberRoleHost,
		Status:      domain.MemberStatusApproved,
		Connected:   false,
		RequestedAt: now,
		ApprovedAt:  ptrTime(now),
		LastSeenAt:  now,
	}
	roomRecord := domain.Room{
		ID:             roomID,
		State:          domain.RoomStateActive,
		Secret:         secret,
		CreatedAt:      now,
		LastActivityAt: now,
		ExpiresAt:      now.Add(m.cfg.RoomTTL),
	}

	if err := m.storage.CreateRoom(roomID); err != nil {
		return nil, nil, nil, err
	}

	m.mu.Lock()
	m.rooms[roomID] = &runtimeRoom{
		Room:          roomRecord,
		HostKey:       hostKey,
		activeUploads: map[string]struct{}{},
		activeStreams: map[string]int{},
		members:       map[string]*domain.RoomMember{hostMember.ID: hostMember},
	}
	if hostKey != "" {
		m.hostRooms[hostKey] = roomID
	}
	m.tokenRooms[secret] = roomID
	m.mu.Unlock()

	return cloneRoom(roomRecord), cloneMember(hostMember), map[string]string{
		"local_ip": m.cfg.LocalIP,
		"token":    secret,
	}, nil
}

func (m *Manager) RequestJoin(token, clientID, label string) (*domain.Room, *domain.RoomMember, error) {
	runtime, err := m.getByToken(token)
	if err != nil {
		return nil, nil, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()

	if runtime.Room.State != domain.RoomStateActive {
		return nil, nil, ErrJoinRejected
	}

	now := time.Now().UTC()
	if clientID == "" {
		clientID = uuid.NewString()
	}
	if label == "" {
		label = guestLabel(len(runtime.members))
	}
	for _, existing := range runtime.members {
		if existing.ClientID == clientID {
			existing.Label = label
			existing.LastSeenAt = now
			if existing.Status == domain.MemberStatusApproved {
				m.bumpLocked(runtime)
				return cloneRoom(runtime.Room), cloneMember(existing), nil
			}
			existing.Status = domain.MemberStatusPending
			existing.RequestedAt = now
			m.bumpLocked(runtime)
			m.hub.Broadcast(runtime.Room.ID, "DEVICE_JOIN_REQUEST", map[string]string{
				"member_id": existing.ID,
				"client_id": existing.ClientID,
				"label":     existing.Label,
			})
			return cloneRoom(runtime.Room), cloneMember(existing), nil
		}
	}
	member := &domain.RoomMember{
		ID:          uuid.NewString(),
		RoomID:      runtime.Room.ID,
		ClientID:    clientID,
		Label:       label,
		Role:        domain.MemberRoleGuest,
		Status:      domain.MemberStatusPending,
		Connected:   false,
		RequestedAt: now,
		LastSeenAt:  now,
	}
	runtime.members[member.ID] = member
	m.bumpLocked(runtime)

	m.hub.Broadcast(runtime.Room.ID, "DEVICE_JOIN_REQUEST", map[string]string{
		"member_id": member.ID,
		"client_id": member.ClientID,
		"label":     member.Label,
	})

	return cloneRoom(runtime.Room), cloneMember(member), nil
}

func (m *Manager) ApproveMember(roomID, memberID string) (*domain.RoomMember, error) {
	runtime, err := m.get(roomID)
	if err != nil {
		return nil, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()

	member, ok := runtime.members[memberID]
	if !ok {
		return nil, ErrMemberNotFound
	}
	now := time.Now().UTC()
	member.Status = domain.MemberStatusApproved
	member.ApprovedAt = ptrTime(now)
	member.LastSeenAt = now
	m.bumpLocked(runtime)

	m.hub.Broadcast(roomID, "MEMBER_APPROVED", map[string]string{
		"member_id": member.ID,
		"label":     member.Label,
	})
	return cloneMember(member), nil
}

func (m *Manager) RejectMember(roomID, memberID string) (*domain.RoomMember, error) {
	runtime, err := m.get(roomID)
	if err != nil {
		return nil, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()

	member, ok := runtime.members[memberID]
	if !ok {
		return nil, ErrMemberNotFound
	}
	member.Status = domain.MemberStatusRejected
	member.Connected = false
	member.LastSeenAt = time.Now().UTC()
	m.bumpLocked(runtime)

	m.hub.Broadcast(roomID, "MEMBER_REJECTED", map[string]string{
		"member_id": member.ID,
		"label":     member.Label,
	})
	return cloneMember(member), nil
}

func (m *Manager) GetRoom(roomID string) (*domain.Room, error) {
	runtime, err := m.get(roomID)
	if err != nil {
		return nil, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	return cloneRoom(runtime.Room), nil
}

func (m *Manager) GetMember(roomID, memberID string) (*domain.RoomMember, error) {
	runtime, err := m.get(roomID)
	if err != nil {
		return nil, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	member, ok := runtime.members[memberID]
	if !ok {
		return nil, ErrMemberNotFound
	}
	return cloneMember(member), nil
}

func (m *Manager) DeleteRoom(roomID string) error {
	if _, err := m.get(roomID); err != nil {
		return err
	}
	m.deleteRoom(roomID)
	return nil
}

func (m *Manager) ListPendingMembers(roomID string) ([]domain.RoomMember, error) {
	return m.listMembersByStatus(roomID, domain.MemberStatusPending)
}

func (m *Manager) ListApprovedMembers(roomID string) ([]domain.RoomMember, error) {
	return m.listMembersByStatus(roomID, domain.MemberStatusApproved)
}

func (m *Manager) RemoveMember(roomID, memberID string) error {
	runtime, err := m.get(roomID)
	if err != nil {
		return err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()

	member, ok := runtime.members[memberID]
	if !ok {
		return ErrMemberNotFound
	}
	if member.Role == domain.MemberRoleHost {
		return ErrCannotRemoveHost
	}
	if member.Connected && runtime.Room.ActiveConnections > 0 {
		runtime.Room.ActiveConnections--
	}
	delete(runtime.members, memberID)
	m.bumpLocked(runtime)

	m.hub.Broadcast(roomID, "MEMBER_REMOVED", map[string]string{
		"member_id": member.ID,
		"label":     member.Label,
	})
	return nil
}

func (m *Manager) listMembersByStatus(roomID string, status domain.MemberStatus) ([]domain.RoomMember, error) {
	runtime, err := m.get(roomID)
	if err != nil {
		return nil, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()

	members := make([]domain.RoomMember, 0, len(runtime.members))
	for _, member := range runtime.members {
		if member.Status == status {
			members = append(members, *cloneMember(member))
		}
	}
	return members, nil
}

func (m *Manager) TouchMember(roomID, memberID string) error {
	runtime, err := m.get(roomID)
	if err != nil {
		return err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	member, ok := runtime.members[memberID]
	if !ok {
		return ErrMemberNotFound
	}
	member.LastSeenAt = time.Now().UTC()
	m.bumpLocked(runtime)
	return nil
}

func (m *Manager) RegisterConnection(roomID, memberID string) error {
	runtime, err := m.get(roomID)
	if err != nil {
		return err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	member, ok := runtime.members[memberID]
	if !ok {
		return ErrMemberNotFound
	}
	if runtime.Room.State != domain.RoomStateActive {
		return ErrRoomExpired
	}
	if member.Status != domain.MemberStatusApproved {
		return ErrApprovalRequired
	}
	if !member.Connected {
		member.Connected = true
		runtime.Room.ActiveConnections++
	}
	member.LastSeenAt = time.Now().UTC()
	m.bumpLocked(runtime)
	m.hub.Broadcast(roomID, "MEMBER_CONNECTED", map[string]string{
		"member_id": member.ID,
		"label":     member.Label,
	})
	return nil
}

func (m *Manager) LeaveRoom(roomID, memberID string) {
	runtime, err := m.get(roomID)
	if err != nil {
		return
	}
	runtime.mu.Lock()
	member, ok := runtime.members[memberID]
	if ok && member.Connected {
		member.Connected = false
		member.LastSeenAt = time.Now().UTC()
		if runtime.Room.ActiveConnections > 0 {
			runtime.Room.ActiveConnections--
		}
	}
	m.bumpLocked(runtime)
	clone := cloneMember(member)
	runtime.mu.Unlock()

	if clone != nil {
		m.hub.Broadcast(roomID, "MEMBER_DISCONNECTED", map[string]string{
			"member_id": clone.ID,
			"label":     clone.Label,
		})
	}
}

func (m *Manager) MarkActivity(roomID string) error {
	runtime, err := m.get(roomID)
	if err != nil {
		return err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	m.bumpLocked(runtime)
	return nil
}

func (m *Manager) AllowNewUpload(roomID string) error {
	runtime, err := m.get(roomID)
	if err != nil {
		return err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.Room.State != domain.RoomStateActive {
		return ErrRoomExpired
	}
	m.bumpLocked(runtime)
	return nil
}

func (m *Manager) RegisterUpload(roomID, uploadID string) error {
	runtime, err := m.get(roomID)
	if err != nil {
		return err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.Room.State != domain.RoomStateActive {
		return ErrRoomExpired
	}
	runtime.activeUploads[uploadID] = struct{}{}
	runtime.Room.ActiveTransfers++
	m.bumpLocked(runtime)
	return nil
}

func (m *Manager) FinishUpload(roomID, uploadID string) {
	runtime, err := m.get(roomID)
	if err != nil {
		return
	}
	runtime.mu.Lock()
	if _, ok := runtime.activeUploads[uploadID]; ok {
		delete(runtime.activeUploads, uploadID)
		if runtime.Room.ActiveTransfers > 0 {
			runtime.Room.ActiveTransfers--
		}
	}
	m.bumpLocked(runtime)
	shouldDelete := runtime.Room.State == domain.RoomStateExpiring && runtime.Room.ActiveTransfers == 0
	runtime.mu.Unlock()

	if shouldDelete {
		go m.deleteRoom(roomID)
	}
}

func (m *Manager) RegisterStream(roomID, fileID string) error {
	runtime, err := m.get(roomID)
	if err != nil {
		return err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.Room.State != domain.RoomStateActive {
		return ErrRoomExpired
	}
	runtime.activeStreams[fileID]++
	runtime.Room.ActiveTransfers++
	m.bumpLocked(runtime)
	return nil
}

func (m *Manager) FinishStream(roomID, fileID string) {
	runtime, err := m.get(roomID)
	if err != nil {
		return
	}
	runtime.mu.Lock()
	if runtime.activeStreams[fileID] > 0 {
		runtime.activeStreams[fileID]--
		if runtime.activeStreams[fileID] == 0 {
			delete(runtime.activeStreams, fileID)
		}
		if runtime.Room.ActiveTransfers > 0 {
			runtime.Room.ActiveTransfers--
		}
	}
	m.bumpLocked(runtime)
	shouldDelete := runtime.Room.State == domain.RoomStateExpiring && runtime.Room.ActiveTransfers == 0
	runtime.mu.Unlock()

	if shouldDelete {
		go m.deleteRoom(roomID)
	}
}

func (m *Manager) get(roomID string) (*runtimeRoom, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	runtime, ok := m.rooms[roomID]
	if !ok {
		return nil, ErrRoomMissing
	}
	return runtime, nil
}

func (m *Manager) getByToken(token string) (*runtimeRoom, error) {
	m.mu.RLock()
	roomID, ok := m.tokenRooms[token]
	if !ok {
		m.mu.RUnlock()
		return nil, ErrRoomMissing
	}
	runtime, ok := m.rooms[roomID]
	m.mu.RUnlock()
	if !ok {
		return nil, ErrRoomMissing
	}
	return runtime, nil
}

func (m *Manager) reaper() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	const disconnectedMemberTTL = 30 * time.Minute

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			now := time.Now().UTC()
			var warnSoon []string
			var expiring []string
			var deleting []string
			type staleMember struct {
				roomID string
				member domain.RoomMember
			}
			var staleMembers []staleMember

			m.mu.RLock()
			for roomID, runtime := range m.rooms {
				runtime.mu.Lock()
				for _, member := range runtime.members {
					if member.Role == domain.MemberRoleHost {
						continue
					}
					if member.Status == domain.MemberStatusApproved && !member.Connected && now.Sub(member.LastSeenAt) >= disconnectedMemberTTL {
						staleMembers = append(staleMembers, staleMember{
							roomID: roomID,
							member: *cloneMember(member),
						})
						delete(runtime.members, member.ID)
					}
				}
				timeLeft := runtime.Room.ExpiresAt.Sub(now)
				if runtime.Room.State == domain.RoomStateActive && !runtime.Room.WarnedExpiringSoon && timeLeft <= 3*time.Minute && timeLeft > 0 {
					runtime.Room.WarnedExpiringSoon = true
					warnSoon = append(warnSoon, roomID)
				}
				if runtime.Room.State == domain.RoomStateActive && now.Sub(runtime.Room.LastActivityAt) >= m.cfg.RoomTTL {
					runtime.Room.State = domain.RoomStateExpiring
					runtime.Room.ExpiryStartedAt = now
					expiring = append(expiring, roomID)
				}
				if runtime.Room.State == domain.RoomStateExpiring && (runtime.Room.ActiveTransfers == 0 || now.Sub(runtime.Room.ExpiryStartedAt) >= m.cfg.RoomExpiryGrace) {
					deleting = append(deleting, roomID)
				}
				runtime.mu.Unlock()
			}
			m.mu.RUnlock()

			for _, roomID := range warnSoon {
				m.hub.Broadcast(roomID, "ROOM_EXPIRING_SOON", map[string]interface{}{
					"room_id":      roomID,
					"seconds_left": 180,
				})
			}
			for _, roomID := range expiring {
				m.hub.Broadcast(roomID, "ROOM_EXPIRING", map[string]string{"room_id": roomID})
			}
			for _, staleMember := range staleMembers {
				m.hub.Broadcast(staleMember.roomID, "MEMBER_REMOVED", map[string]string{
					"member_id": staleMember.member.ID,
					"label":     staleMember.member.Label,
				})
			}
			for _, roomID := range deleting {
				m.deleteRoom(roomID)
			}
		}
	}
}

func (m *Manager) deleteRoom(roomID string) {
	m.mu.Lock()
	runtime, ok := m.rooms[roomID]
	if !ok {
		m.mu.Unlock()
		return
	}
	hostKey := runtime.HostKey
	runtime.mu.Lock()
	if runtime.Room.ActiveTransfers > 0 && time.Since(runtime.Room.ExpiryStartedAt) < m.cfg.RoomExpiryGrace {
		runtime.mu.Unlock()
		m.mu.Unlock()
		return
	}
	runtime.Room.State = domain.RoomStateDeleted
	runtime.mu.Unlock()
	delete(m.rooms, roomID)
	if hostKey != "" && m.hostRooms[hostKey] == roomID {
		delete(m.hostRooms, hostKey)
	}
	if m.tokenRooms[runtime.Room.Secret] == roomID {
		delete(m.tokenRooms, runtime.Room.Secret)
	}
	m.mu.Unlock()

	if err := m.storage.DeleteRoom(roomID); err != nil {
		m.logger.Error("delete room failed", "room_id", roomID, "error", err)
	}
	m.hub.Broadcast(roomID, "ROOM_DELETED", map[string]string{"room_id": roomID})
}

func (m *Manager) bumpLocked(runtime *runtimeRoom) {
	now := time.Now().UTC()
	runtime.Room.LastActivityAt = now
	if runtime.Room.State == domain.RoomStateActive {
		runtime.Room.ExpiresAt = now.Add(m.cfg.RoomTTL)
		runtime.Room.WarnedExpiringSoon = false
	}
}

func (m *Manager) generateRoomCode() (string, error) {
	for range 1024 {
		code, err := randomCode(8)
		if err != nil {
			return "", err
		}
		m.mu.RLock()
		_, exists := m.rooms[code]
		m.mu.RUnlock()
		if !exists {
			return code, nil
		}
	}
	return "", errors.New("unable to allocate room id")
}

func randomCode(length int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var builder strings.Builder
	builder.Grow(length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		builder.WriteByte(alphabet[n.Int64()])
	}
	return builder.String(), nil
}

func generateSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

func guestLabel(existing int) string {
	_ = existing
	return "Guest " + strings.ToUpper(uuid.NewString()[:4])
}

func cloneRoom(roomRecord domain.Room) *domain.Room {
	clone := roomRecord
	return &clone
}

func cloneMember(member *domain.RoomMember) *domain.RoomMember {
	if member == nil {
		return nil
	}
	clone := *member
	return &clone
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
