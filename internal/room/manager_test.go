package room

import (
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"locodis/internal/config"
	"locodis/internal/domain"
	"locodis/internal/storage"
	"locodis/internal/ws"
)

func TestCreateRoomUsesShortCodeAndHostMember(t *testing.T) {
	t.Parallel()

	manager := newTestManager(t)
	roomRecord, hostMember, _, err := manager.CreateRoom("host-key", "host-client")
	if err != nil {
		t.Fatalf("create room failed: %v", err)
	}
	if len(roomRecord.ID) != 8 {
		t.Fatalf("expected 8-char room id, got %q", roomRecord.ID)
	}
	if hostMember.Role != domain.MemberRoleHost {
		t.Fatalf("expected host role, got %s", hostMember.Role)
	}
	if hostMember.Status != domain.MemberStatusApproved {
		t.Fatalf("expected approved host, got %s", hostMember.Status)
	}
}

func TestRequestJoinStartsPendingThenApproves(t *testing.T) {
	t.Parallel()

	manager := newTestManager(t)
	roomRecord, _, share, err := manager.CreateRoom("host-key", "host-client")
	if err != nil {
		t.Fatalf("create room failed: %v", err)
	}

	_, member, err := manager.RequestJoin(share["token"], "guest-client", "Guest device")
	if err != nil {
		t.Fatalf("request join failed: %v", err)
	}
	if member.Status != domain.MemberStatusPending {
		t.Fatalf("expected pending member, got %s", member.Status)
	}

	approved, err := manager.ApproveMember(roomRecord.ID, member.ID)
	if err != nil {
		t.Fatalf("approve member failed: %v", err)
	}
	if approved.Status != domain.MemberStatusApproved {
		t.Fatalf("expected approved member, got %s", approved.Status)
	}
}

func TestHostCanOnlyOwnOneActiveRoomAtATime(t *testing.T) {
	t.Parallel()

	manager := newTestManager(t)
	firstRoom, _, _, err := manager.CreateRoom("host-key", "host-client")
	if err != nil {
		t.Fatalf("create first room failed: %v", err)
	}
	if _, _, _, err := manager.CreateRoom("host-key", "host-client-2"); err == nil {
		t.Fatal("expected second active room creation to fail")
	}
	if err := manager.DeleteRoom(firstRoom.ID); err != nil {
		t.Fatalf("delete first room failed: %v", err)
	}
	if _, _, _, err := manager.CreateRoom("host-key", "host-client-3"); err != nil {
		t.Fatalf("expected room creation to succeed after delete: %v", err)
	}
}

func TestRemoveMemberDeletesApprovedGuest(t *testing.T) {
	t.Parallel()

	manager := newTestManager(t)
	roomRecord, _, share, err := manager.CreateRoom("host-key", "host-client")
	if err != nil {
		t.Fatalf("create room failed: %v", err)
	}
	_, member, err := manager.RequestJoin(share["token"], "guest-client", "Guest device")
	if err != nil {
		t.Fatalf("request join failed: %v", err)
	}
	if _, err := manager.ApproveMember(roomRecord.ID, member.ID); err != nil {
		t.Fatalf("approve member failed: %v", err)
	}
	if err := manager.RemoveMember(roomRecord.ID, member.ID); err != nil {
		t.Fatalf("remove member failed: %v", err)
	}
	if _, err := manager.GetMember(roomRecord.ID, member.ID); err == nil {
		t.Fatal("expected removed member lookup to fail")
	}
}

func newTestManager(t *testing.T) *Manager {
	t.Helper()

	root := t.TempDir()
	storageLayer, err := storage.New(filepath.Join(root, "runtime"))
	if err != nil {
		t.Fatalf("storage init failed: %v", err)
	}
	manager := NewManager(config.Config{
		RoomTTL:         15 * time.Minute,
		RoomExpiryGrace: 2 * time.Minute,
		TOTPPeriod:      30,
		TOTPSkew:        1,
		LocalIP:         "10.0.0.5",
	}, storageLayer, ws.NewHub(), slog.Default())
	t.Cleanup(manager.Close)
	return manager
}
