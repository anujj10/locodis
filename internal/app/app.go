package app

import (
	"log/slog"
	"net/http"
	"sync"

	"github.com/google/uuid"

	"locodis/internal/auth"
	"locodis/internal/config"
	"locodis/internal/httpapi"
	"locodis/internal/room"
	"locodis/internal/storage"
	"locodis/internal/upload"
	"locodis/internal/ws"
)

type App struct {
	Config      config.Config
	Router      http.Handler
	Sessions    *auth.SessionManager
	Rooms       *room.Manager
	Storage     *storage.Storage
	StopToken   string
	ShutdownCh  chan struct{}
	stopOnce    sync.Once
	roomManager *room.Manager
}

func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	logger := slog.Default()
	storageLayer, err := storage.New(cfg.StorageRoot)
	if err != nil {
		return nil, err
	}

	hub := ws.NewHub()
	sessionAuth := auth.NewSessionManager()
	stopToken := uuid.NewString()
	shutdownCh := make(chan struct{})
	roomManager := room.NewManager(cfg, storageLayer, hub, logger)
	uploadService := upload.NewService(storageLayer, roomManager, hub, logger)

	router := httpapi.NewRouter(cfg, roomManager, storageLayer, uploadService, hub, sessionAuth, logger, stopToken, func() {
		select {
		case <-shutdownCh:
		default:
			close(shutdownCh)
		}
	})

	return &App{
		Config:      cfg,
		Router:      router,
		Sessions:    sessionAuth,
		Rooms:       roomManager,
		Storage:     storageLayer,
		StopToken:   stopToken,
		ShutdownCh:  shutdownCh,
		roomManager: roomManager,
	}, nil
}

func (a *App) Close() {
	a.roomManager.Close()
	_ = a.Storage.Close()
}

func (a *App) RequestShutdown() {
	a.stopOnce.Do(func() {
		close(a.ShutdownCh)
	})
}
