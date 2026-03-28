package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"github.com/google/uuid"

	"locodis/internal/app"
	"locodis/internal/auth"
)

const stateFileName = "locodis.state.json"

type State struct {
	PID         int    `json:"pid"`
	Port        string `json:"port"`
	LocalIP     string `json:"local_ip"`
	RoomID      string `json:"room_id"`
	RoomToken   string `json:"room_token"`
	HostSession string `json:"host_session"`
	StopToken   string `json:"stop_token"`
}

func Start() error {
	application, err := app.New()
	if err != nil {
		return err
	}
	defer func() {
		// Close is called again on shutdown, but this guards early startup failures.
		if application != nil {
			application.Close()
		}
	}()

	if err := os.MkdirAll(application.Config.RuntimeDir, 0o755); err != nil {
		return err
	}

	hostKey := uuid.NewString()
	hostClientID := uuid.NewString()
	roomRecord, hostMember, share, err := application.Rooms.CreateRoom(hostKey, hostClientID)
	if err != nil {
		return err
	}
	hostSession, err := application.Sessions.Issue(auth.SessionClaims{
		RoomID:   roomRecord.ID,
		ClientID: hostMember.ClientID,
		MemberID: hostMember.ID,
		Role:     hostMember.Role,
		Status:   hostMember.Status,
	}, application.Config.SessionTTL)
	if err != nil {
		return err
	}

	state := State{
		PID:         os.Getpid(),
		Port:        listenPort(application.Config.ListenAddr),
		LocalIP:     application.Config.LocalIP,
		RoomID:      roomRecord.ID,
		RoomToken:   share["token"],
		HostSession: hostSession,
		StopToken:   application.StopToken,
	}
	if err := writeState(application.Config.RuntimeDir, state); err != nil {
		return err
	}

	server := &http.Server{
		Addr:              application.Config.ListenAddr,
		Handler:           application.Router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	if err := waitForListener(application.Config.ListenAddr, 2*time.Second); err != nil {
		application.Close()
		return err
	}

	fmt.Println("Locodis is running")
	fmt.Printf("Room token: %s\n", state.RoomToken)
	fmt.Printf("Join URL: %s\n", buildJoinLink(state.LocalIP, state.Port, state.RoomToken))
	fmt.Println()
	printQR(buildJoinLink(state.LocalIP, state.Port, state.RoomToken))

	hostURL := fmt.Sprintf("http://localhost:%s/?session=%s", state.Port, hostSession)
	if err := openBrowser(hostURL); err != nil {
		fmt.Printf("Open this URL manually: %s\n", hostURL)
	}

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			application.Close()
			_ = removeState(application.Config.RuntimeDir)
			return err
		}
	case <-application.ShutdownCh:
	case <-waitForSignal():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	application.Close()
	_ = removeState(application.Config.RuntimeDir)
	return nil
}

func Stop() error {
	state, err := readState(defaultRuntimeDir())
	if err != nil {
		return err
	}
	port := state.Port
	if port == "" {
		port = "8080"
	}
	stopURL := fmt.Sprintf("http://127.0.0.1:%s/internal/stop?token=%s", port, url.QueryEscape(state.StopToken))
	req, err := http.NewRequest(http.MethodPost, stopURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		_ = removeState(defaultRuntimeDir())
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("stop request failed: %s", resp.Status)
	}
	return nil
}

func writeState(runtimeDir string, state State) error {
	path := filepath.Join(runtimeDir, stateFileName)
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func readState(runtimeDir string) (State, error) {
	data, err := os.ReadFile(filepath.Join(runtimeDir, stateFileName))
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	return state, nil
}

func removeState(runtimeDir string) error {
	return os.Remove(filepath.Join(runtimeDir, stateFileName))
}

func defaultRuntimeDir() string {
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, "runtime")
	}
	return "runtime"
}

func listenPort(addr string) string {
	if addr == "" {
		return "8080"
	}
	if !strings.Contains(addr, ":") {
		return addr
	}
	if _, port, err := net.SplitHostPort(normalizeListenAddr(addr)); err == nil && port != "" {
		return port
	}
	return "8080"
}

func normalizeListenAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "0.0.0.0" + addr
	}
	return addr
}

func waitForListener(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", normalizeListenAddr(addr), 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("server failed to start")
}

func printQR(payload string) {
	code, err := qr.Encode(payload, qr.L, qr.Auto)
	if err != nil {
		fmt.Fprintf(os.Stderr, "QR generation failed: %v\nPayload: %s\n", err, payload)
		fmt.Println(payload)
		return
	}
	minSize := code.Bounds().Dx()
	scaled, err := barcode.Scale(code, minSize, minSize)
	if err != nil {
		fmt.Fprintf(os.Stderr, "QR scaling failed: %v\nPayload: %s\n", err, payload)
		fmt.Println(payload)
		return
	}
	fmt.Println("Scan this QR:")
	renderTerminalQR(scaled)
}

func buildJoinLink(localIP, port, token string) string {
	return fmt.Sprintf("http://%s:%s/j/%s", localIP, port, token)
}

func renderTerminalQR(img barcode.Barcode) {
	bounds := img.Bounds()
	margin := 2
	for y := bounds.Min.Y - margin; y < bounds.Max.Y+margin; y += 2 {
		var row strings.Builder
		for x := bounds.Min.X - margin; x < bounds.Max.X+margin; x++ {
			topDark := pixelDarkAt(img, x, y, bounds)
			bottomDark := pixelDarkAt(img, x, y+1, bounds)
			row.WriteRune(qrRune(topDark, bottomDark))
		}
		fmt.Println(row.String())
	}
}

func pixelDarkAt(img barcode.Barcode, x, y int, bounds image.Rectangle) bool {
	if x < bounds.Min.X || x >= bounds.Max.X || y < bounds.Min.Y || y >= bounds.Max.Y {
		return false
	}
	return isDark(img.At(x, y))
}

func qrRune(topDark, bottomDark bool) rune {
	switch {
	case topDark && bottomDark:
		return '█'
	case topDark:
		return '▀'
	case bottomDark:
		return '▄'
	default:
		return ' '
	}
}

func isDark(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
	return lum < 0.5*65535
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

func waitForSignal() <-chan os.Signal {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	return ch
}

