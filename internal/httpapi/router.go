package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"locodis/internal/auth"
	"locodis/internal/config"
	"locodis/internal/domain"
	"locodis/internal/room"
	"locodis/internal/storage"
	"locodis/internal/upload"
	"locodis/internal/webui"
	"locodis/internal/ws"
)

type RouterDeps struct {
	cfg      config.Config
	rooms    *room.Manager
	storage  *storage.Storage
	uploads  *upload.Service
	hub      *ws.Hub
	sessions *auth.SessionManager
	logger   *slog.Logger
	stopToken string
	shutdown  func()
}

func NewRouter(cfg config.Config, rooms *room.Manager, storageLayer *storage.Storage, uploads *upload.Service, hub *ws.Hub, sessions *auth.SessionManager, logger *slog.Logger, stopToken string, shutdown func()) http.Handler {
	deps := &RouterDeps{
		cfg:      cfg,
		rooms:    rooms,
		storage:  storageLayer,
		uploads:  uploads,
		hub:      hub,
		sessions: sessions,
		logger:   logger,
		stopToken: stopToken,
		shutdown:  shutdown,
	}

	r := chi.NewRouter()
	r.Post("/internal/stop", deps.stopServer)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/j/{token}", deps.shortJoinRedirect)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/rooms", deps.createRoom)
		r.Post("/rooms/join", deps.joinRoom)

		r.Group(func(r chi.Router) {
			r.Use(deps.requireSession)
			r.Get("/session", deps.getSession)
		})

		r.Group(func(r chi.Router) {
			r.Use(deps.requireApprovedSession)
			r.Get("/rooms/{roomID}", deps.getRoom)
			r.Get("/rooms/{roomID}/files", deps.listFiles)
			r.Delete("/rooms/{roomID}/files/{fileID}", deps.deleteFile)
			r.Post("/rooms/{roomID}/uploads", deps.initUpload)
			r.Put("/rooms/{roomID}/uploads/{uploadID}/chunks/{chunkIndex}", deps.uploadChunk)
			r.Get("/rooms/{roomID}/files/{fileID}/download", deps.downloadFile)
			r.Get("/rooms/{roomID}/files/{fileID}/content", deps.contentFile)
		})

		r.Get("/ws", deps.serveWS)

		r.Group(func(r chi.Router) {
			r.Use(deps.requireHostSession)
			r.Delete("/rooms/{roomID}", deps.deleteRoom)
			r.Get("/rooms/{roomID}/requests", deps.listPendingRequests)
			r.Post("/rooms/{roomID}/requests/{memberID}/approve", deps.approveRequest)
			r.Post("/rooms/{roomID}/requests/{memberID}/reject", deps.rejectRequest)
			r.Get("/rooms/{roomID}/members", deps.listMembers)
			r.Delete("/rooms/{roomID}/members/{memberID}", deps.removeMember)
		})
	})

	r.Handle("/*", webui.Handler())
	return r
}

type ctxKey string

const sessionClaimsKey ctxKey = "sessionClaims"

type joinRequest struct {
	Token    string `json:"token"`
	ClientID string `json:"client_id"`
	Label    string `json:"label"`
}

type createRoomRequest struct {
	HostKey string `json:"host_key"`
}

type initUploadRequest struct {
	FileName       string `json:"file_name"`
	SizeBytes      int64  `json:"size_bytes"`
	ChunkSizeBytes int64  `json:"chunk_size_bytes"`
}

func (d *RouterDeps) createRoom(w http.ResponseWriter, r *http.Request) {
	var req createRoomRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	clientID := uuid.NewString()
	roomRecord, hostMember, payload, err := d.rooms.CreateRoom(strings.TrimSpace(req.HostKey), clientID)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	sessionToken, err := d.sessions.Issue(auth.SessionClaims{
		RoomID:   roomRecord.ID,
		ClientID: hostMember.ClientID,
		MemberID: hostMember.ID,
		Role:     hostMember.Role,
		Status:   hostMember.Status,
	}, d.cfg.SessionTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"room":          roomRecord,
		"member":        hostMember,
		"session_token": sessionToken,
		"share":         d.hostSharePayload(payload["secret"]),
		"ws_url":        "/api/v1/ws?session=" + sessionToken,
	})
}

func (d *RouterDeps) joinRoom(w http.ResponseWriter, r *http.Request) {
	var req joinRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	roomRecord, member, err := d.rooms.RequestJoin(strings.TrimSpace(req.Token), strings.TrimSpace(req.ClientID), strings.TrimSpace(req.Label))
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, room.ErrJoinRejected) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}

	sessionToken, err := d.sessions.Issue(auth.SessionClaims{
		RoomID:   roomRecord.ID,
		ClientID: member.ClientID,
		MemberID: member.ID,
		Role:     member.Role,
		Status:   member.Status,
	}, d.cfg.SessionTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"room":          roomRecord,
		"member":        member,
		"session_token": sessionToken,
		"status":        member.Status,
	})
}

func (d *RouterDeps) stopServer(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		token = r.Header.Get("X-Locodis-Stop-Token")
	}
	if token == "" || token != d.stopToken {
		writeError(w, http.StatusUnauthorized, errors.New("invalid stop token"))
		return
	}
	if d.shutdown != nil {
		go d.shutdown()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *RouterDeps) shortJoinRedirect(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(chi.URLParam(r, "token"))
	target := "/"
	if token != "" {
		target = "/?token=" + token
	}
	http.Redirect(w, r, target, http.StatusTemporaryRedirect)
}

func (d *RouterDeps) getSession(w http.ResponseWriter, r *http.Request) {
	claims := sessionClaimsFromContext(r.Context())
	roomRecord, err := d.rooms.GetRoom(claims.RoomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	member, err := d.rooms.GetMember(claims.RoomID, claims.MemberID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	resp := map[string]interface{}{
		"room":   roomRecord,
		"member": member,
	}
	if member.Role == domain.MemberRoleHost {
		resp["share"] = d.hostSharePayload(roomRecord.Secret)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (d *RouterDeps) getRoom(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	roomRecord, err := d.rooms.GetRoom(roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, roomRecord)
}

func (d *RouterDeps) listPendingRequests(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	members, err := d.rooms.ListPendingMembers(roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"requests": members})
}

func (d *RouterDeps) deleteRoom(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	if err := d.rooms.DeleteRoom(roomID); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *RouterDeps) approveRequest(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	memberID := chi.URLParam(r, "memberID")
	member, err := d.rooms.ApproveMember(roomID, memberID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, member)
}

func (d *RouterDeps) rejectRequest(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	memberID := chi.URLParam(r, "memberID")
	member, err := d.rooms.RejectMember(roomID, memberID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, member)
}

func (d *RouterDeps) listMembers(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	members, err := d.rooms.ListApprovedMembers(roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"members": members})
}

func (d *RouterDeps) removeMember(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	memberID := chi.URLParam(r, "memberID")
	if err := d.rooms.RemoveMember(roomID, memberID); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, room.ErrMemberNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *RouterDeps) listFiles(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	files, err := d.storage.ListFiles(roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	_ = d.rooms.MarkActivity(roomID)
	writeJSON(w, http.StatusOK, map[string]interface{}{"files": files})
}

func (d *RouterDeps) deleteFile(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	fileID := chi.URLParam(r, "fileID")
	if err := d.storage.DeleteFile(roomID, fileID); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, storage.ErrFileNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	_ = d.rooms.MarkActivity(roomID)
	d.hub.Broadcast(roomID, "FILE_DELETED", map[string]string{"file_id": fileID})
	w.WriteHeader(http.StatusNoContent)
}

func (d *RouterDeps) initUpload(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	var req initUploadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.ChunkSizeBytes > d.cfg.ChunkMaxBytes {
		writeError(w, http.StatusBadRequest, errors.New("chunk size exceeds configured max"))
		return
	}
	record, err := d.uploads.InitUpload(roomID, req.FileName, req.SizeBytes, req.ChunkSizeBytes)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, room.ErrRoomExpired) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (d *RouterDeps) uploadChunk(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	uploadID := chi.URLParam(r, "uploadID")
	chunkIndex, err := parseChunkIndex(chi.URLParam(r, "chunkIndex"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	record, fileRecord, err := d.uploads.WriteChunk(roomID, uploadID, chunkIndex, http.MaxBytesReader(w, r.Body, d.cfg.ChunkMaxBytes), r.ContentLength)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, upload.ErrChunkAlreadyReceived), errors.Is(err, upload.ErrChunkOutOfRange):
			status = http.StatusConflict
		case errors.Is(err, storage.ErrUploadNotFound):
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	if fileRecord != nil {
		writeJSON(w, http.StatusCreated, map[string]interface{}{
			"upload": record,
			"file":   fileRecord,
		})
		return
	}
	writeJSON(w, http.StatusAccepted, record)
}

func (d *RouterDeps) downloadFile(w http.ResponseWriter, r *http.Request) {
	d.serveFile(w, r, true)
}

func (d *RouterDeps) contentFile(w http.ResponseWriter, r *http.Request) {
	d.serveFile(w, r, false)
}

func (d *RouterDeps) serveFile(w http.ResponseWriter, r *http.Request, attachment bool) {
	roomID := chi.URLParam(r, "roomID")
	fileID := chi.URLParam(r, "fileID")

	fileRecord, err := d.storage.GetFile(roomID, fileID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err := d.rooms.RegisterStream(roomID, fileID); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	fileRecord, err = d.storage.IncrementStreamRef(roomID, fileID)
	if err != nil {
		d.rooms.FinishStream(roomID, fileID)
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	defer func() {
		d.rooms.FinishStream(roomID, fileID)
		_, _ = d.storage.DecrementStreamRef(roomID, fileID)
		_ = d.storage.TryFinalizePendingDelete(roomID, fileID)
	}()

	file, err := d.storage.OpenFile(fileRecord.StoragePath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer file.Close()

	if attachment {
		w.Header().Set("Content-Disposition", "attachment; filename=\""+sanitizeHeaderValue(fileRecord.Name)+"\"")
	}
	w.Header().Set("Content-Type", fileRecord.MIMEType)
	w.Header().Set("Accept-Ranges", "bytes")
	_ = d.rooms.MarkActivity(roomID)
	http.ServeContent(w, r, fileRecord.Name, fileRecord.CreatedAt, file)
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (d *RouterDeps) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	sessionToken := r.URL.Query().Get("session")
	joinToken := r.URL.Query().Get("token")
	var claims auth.SessionClaims
	var roomID string
	var memberID string
	var connected bool
	var pendingGuest bool

	if sessionToken != "" {
		var err error
		claims, err = d.sessions.Verify(sessionToken)
		if err != nil {
			_ = conn.Close()
			return
		}
		roomID = claims.RoomID
		memberID = claims.MemberID
		member, err := d.rooms.GetMember(roomID, memberID)
		if err != nil {
			_ = conn.Close()
			return
		}
		claims.Status = member.Status
		claims.Role = member.Role
		claims.ClientID = member.ClientID
		if member.Status == domain.MemberStatusApproved {
			if err := d.rooms.RegisterConnection(roomID, memberID); err != nil {
				_ = conn.Close()
				return
			}
			connected = true
		}
		d.hub.Register(roomID, conn)
	} else if joinToken != "" {
		pendingGuest = true
		if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"READY"}`)); err != nil {
			_ = conn.Close()
			return
		}
	} else {
		writeError(w, http.StatusUnauthorized, errors.New("missing session or token"))
		_ = conn.Close()
		return
	}

	defer func() {
		if roomID != "" {
			d.hub.Unregister(roomID, conn)
			if connected {
				d.rooms.LeaveRoom(roomID, memberID)
			}
		}
		conn.Close()
	}()

	if !pendingGuest {
		_ = conn.WriteJSON(domain.Event{
			Type:      "CONNECTED",
			RoomID:    roomID,
			Timestamp: time.Now().UTC(),
			Payload: map[string]string{
				"client_id": claims.ClientID,
				"member_id": claims.MemberID,
			},
		})
	}

	for {
		if err := conn.SetReadDeadline(time.Now().Add(60 * time.Second)); err != nil {
			return
		}
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if pendingGuest {
			var joinMsg struct {
				Type     string `json:"type"`
				ClientID string `json:"client_id"`
				Label    string `json:"label"`
			}
			if err := json.Unmarshal(payload, &joinMsg); err != nil {
				_ = conn.WriteJSON(domain.Event{Type: "ERROR", Timestamp: time.Now().UTC(), Payload: map[string]string{"message": "invalid join request"}})
				return
			}
			if strings.ToUpper(strings.TrimSpace(joinMsg.Type)) != "JOIN_REQUEST" {
				_ = conn.WriteJSON(domain.Event{Type: "ERROR", Timestamp: time.Now().UTC(), Payload: map[string]string{"message": "expected JOIN_REQUEST"}})
				return
			}
			if joinMsg.ClientID == "" {
				joinMsg.ClientID = uuid.NewString()
			}
			roomRecord, member, err := d.rooms.RequestJoin(joinToken, joinMsg.ClientID, joinMsg.Label)
			if err != nil {
				_ = conn.WriteJSON(domain.Event{Type: "ERROR", Timestamp: time.Now().UTC(), Payload: map[string]string{"message": err.Error()}})
				return
			}
			sessionToken, err := d.sessions.Issue(auth.SessionClaims{
				RoomID:   roomRecord.ID,
				ClientID: member.ClientID,
				MemberID: member.ID,
				Role:     member.Role,
				Status:   member.Status,
			}, d.cfg.SessionTTL)
			if err != nil {
				_ = conn.WriteJSON(domain.Event{Type: "ERROR", Timestamp: time.Now().UTC(), Payload: map[string]string{"message": err.Error()}})
				return
			}
			roomID = roomRecord.ID
			memberID = member.ID
			claims = auth.SessionClaims{
				RoomID:   roomRecord.ID,
				ClientID: member.ClientID,
				MemberID: member.ID,
				Role:     member.Role,
				Status:   member.Status,
			}
			d.hub.Register(roomID, conn)
			_ = conn.WriteJSON(domain.Event{
				Type:      "SESSION_READY",
				RoomID:    roomID,
				Timestamp: time.Now().UTC(),
				Payload: map[string]interface{}{
					"room":          roomRecord,
					"member":        member,
					"session_token": sessionToken,
					"status":        member.Status,
				},
			})
			pendingGuest = false
			continue
		}

		_ = d.rooms.TouchMember(roomID, memberID)
		switch strings.TrimSpace(string(payload)) {
		case "PING":
			_ = conn.WriteMessage(websocket.TextMessage, []byte("PONG"))
		default:
			_ = conn.WriteJSON(domain.Event{
				Type:      "ACK",
				RoomID:    roomID,
				Timestamp: time.Now().UTC(),
				Payload:   map[string]string{"status": "received"},
			})
		}
	}
}

func (d *RouterDeps) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := extractBearer(r.Header.Get("Authorization"))
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if token == "" {
			writeError(w, http.StatusUnauthorized, errors.New("missing bearer token"))
			return
		}
		claims, err := d.sessions.Verify(token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err)
			return
		}
		roomID := chi.URLParam(r, "roomID")
		if roomID != "" && roomID != claims.RoomID {
			writeError(w, http.StatusForbidden, errors.New("room/session mismatch"))
			return
		}
		member, err := d.rooms.GetMember(claims.RoomID, claims.MemberID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err)
			return
		}
		claims.Role = member.Role
		claims.Status = member.Status
		claims.ClientID = member.ClientID
		ctx := context.WithValue(r.Context(), sessionClaimsKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (d *RouterDeps) requireApprovedSession(next http.Handler) http.Handler {
	return d.requireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := sessionClaimsFromContext(r.Context())
		if claims.Status != domain.MemberStatusApproved {
			writeError(w, http.StatusForbidden, room.ErrApprovalRequired)
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func (d *RouterDeps) requireHostSession(next http.Handler) http.Handler {
	return d.requireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := sessionClaimsFromContext(r.Context())
		if claims.Status != domain.MemberStatusApproved || claims.Role != domain.MemberRoleHost {
			writeError(w, http.StatusForbidden, room.ErrNotHost)
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func sessionClaimsFromContext(ctx context.Context) auth.SessionClaims {
	claims, _ := ctx.Value(sessionClaimsKey).(auth.SessionClaims)
	return claims
}

func extractBearer(header string) string {
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	return ""
}

func parseChunkIndex(raw string) (int, error) {
	var idx int
	_, err := fmt.Sscanf(raw, "%d", &idx)
	return idx, err
}

func sanitizeHeaderValue(value string) string {
	return strings.ReplaceAll(value, "\"", "")
}

func buildJoinLink(cfg config.Config, token string) string {
	host := cfg.LocalIP
	port := "8080"
	if cfg.ListenAddr != "" {
		if _, p, err := net.SplitHostPort(normalizeListenAddr(cfg.ListenAddr)); err == nil && p != "" {
			port = p
		}
	}
	return fmt.Sprintf("http://%s:%s/j/%s", host, port, token)
}

func (d *RouterDeps) hostSharePayload(secret string) map[string]string {
	return map[string]string{
		"local_ip":  d.cfg.LocalIP,
		"token":     secret,
		"join_link": buildJoinLink(d.cfg, secret),
	}
}

func normalizeListenAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "0.0.0.0" + addr
	}
	return addr
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
