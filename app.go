package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kbinani/screenshot"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"snap-rec/internal/platform"
)

type ScreenSnapshotInfo struct {
	Width   int                   `json:"width"`
	Height  int                   `json:"height"`
	OffsetX int                   `json:"offsetX"`
	OffsetY int                   `json:"offsetY"`
	Token   string                `json:"token"`
	Windows []platform.WindowRect `json:"windows"`
}

type App struct {
	ctx        context.Context
	mu         sync.RWMutex
	cfg        AppConfig
	serverPort int
	httpServer *http.Server
	nativeHost platform.Host
	quitting   atomic.Bool

	snapMu       sync.RWMutex
	snapshotPNG  []byte
	snapshotInfo ScreenSnapshotInfo

	longMu       sync.Mutex
	longSession  *LongCaptureSession
	longRegion   [4]int
	longWinWidth int
}

func NewApp() *App {
	return &App{
		cfg: loadAppConfig(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	_ = os.MkdirAll(a.cfg.SaveDir, 0755)
	a.startLocalServer()
	a.nativeHost = platform.StartHost(platform.Callbacks{
		OnAction:      a.triggerFromNative,
		OnQuit:        a.QuitApp,
		GetLanguage:   func() string { return a.GetConfig().Language },
		InitialSnapHK: a.cfg.HotkeyScreenshot,
		InitialRecHK:  a.cfg.HotkeyRecord,
	})
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting.Load() {
		return false
	}
	a.mu.RLock()
	minToTray := a.cfg.MinimizeToTray
	a.mu.RUnlock()
	if minToTray {
		runtime.WindowHide(ctx)
		return true // prevent close, stay in system tray
	}
	return false
}

func (a *App) shutdown(ctx context.Context) {
	if a.nativeHost != nil {
		a.nativeHost.HideRecordBorder()
		a.nativeHost.Stop()
	}
	if a.httpServer != nil {
		_ = a.httpServer.Close()
	}
}

func (a *App) QuitApp() {
	a.quitting.Store(true)
	if a.nativeHost != nil {
		a.nativeHost.HideRecordBorder()
		a.nativeHost.Stop()
	}
	runtime.Quit(a.ctx)
}

func (a *App) HideToTray() {
	runtime.WindowHide(a.ctx)
}

func (a *App) triggerFromNative(action string) {
	switch action {
	case "screenshot":
		runtime.EventsEmit(a.ctx, "native:action", "screenshot")
	case "record":
		runtime.EventsEmit(a.ctx, "native:action", "record")
	case "settings":
		a.RestoreMainWindow()
		runtime.EventsEmit(a.ctx, "native:action", "settings")
	case "home":
		a.RestoreMainWindow()
		runtime.EventsEmit(a.ctx, "native:action", "home")
	case "cancel-long":
		a.CancelLongCapture()
		runtime.EventsEmit(a.ctx, "native:action", "cancel-long")
	}
}

func (a *App) GetServerPort() int {
	return a.serverPort
}

func (a *App) GetConfig() AppConfig {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg
}

func (a *App) SaveConfig(cfg AppConfig) error {
	if cfg.Language == "" {
		cfg.Language = "zh-CN"
	}
	if cfg.SaveDir == "" {
		cfg.SaveDir = defaultSaveDir()
	}
	if cfg.FPS <= 0 || cfg.FPS > 60 {
		cfg.FPS = 24
	}
	if cfg.Quality != "standard" && cfg.Quality != "high" {
		cfg.Quality = "high"
	}
	defShot, defRec := defaultHotkeys()
	if cfg.HotkeyScreenshot == "" {
		cfg.HotkeyScreenshot = defShot
	}
	if cfg.HotkeyRecord == "" {
		cfg.HotkeyRecord = defRec
	}
	if cfg.Theme != "light" && cfg.Theme != "dark" && cfg.Theme != "system" {
		cfg.Theme = "light"
	}
	if err := os.MkdirAll(cfg.SaveDir, 0755); err != nil {
		return err
	}

	_ = platform.SetAutoStart(cfg.AutoStart)

	a.mu.Lock()
	a.cfg = cfg
	a.mu.Unlock()

	if a.nativeHost != nil {
		a.nativeHost.UpdateHotkeys(cfg.HotkeyScreenshot, cfg.HotkeyRecord)
	}
	return saveAppConfig(cfg)
}

func (a *App) SelectSaveDir() (string, error) {
	a.mu.RLock()
	cur := a.cfg.SaveDir
	a.mu.RUnlock()

	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		DefaultDirectory: cur,
		Title:            "Select Save Directory",
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

func (a *App) OpenSaveDir() error {
	a.mu.RLock()
	dir := a.cfg.SaveDir
	a.mu.RUnlock()
	_ = os.MkdirAll(dir, 0755)
	return platform.OpenFolder(dir)
}

// PrepareCapture hides the window, captures the primary display, and expands to fullscreen overlay.
func (a *App) PrepareCapture() (ScreenSnapshotInfo, error) {
	if a.nativeHost != nil {
		a.nativeHost.HideRecordBorder()
	}
	runtime.WindowHide(a.ctx)
	time.Sleep(220 * time.Millisecond)

	bounds := screenshot.GetDisplayBounds(0)
	wins := platform.GetVisibleWindows(bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy())
	img, err := screenshot.CaptureRect(bounds)
	if err != nil {
		runtime.WindowShow(a.ctx)
		return ScreenSnapshotInfo{}, fmt.Errorf("capture screen failed: %w", err)
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		runtime.WindowShow(a.ctx)
		return ScreenSnapshotInfo{}, fmt.Errorf("encode snapshot failed: %w", err)
	}

	info := ScreenSnapshotInfo{
		Width:   bounds.Dx(),
		Height:  bounds.Dy(),
		OffsetX: bounds.Min.X,
		OffsetY: bounds.Min.Y,
		Token:   strconv.FormatInt(time.Now().UnixNano(), 10),
		Windows: wins,
	}

	a.snapMu.Lock()
	a.snapshotPNG = buf.Bytes()
	a.snapshotInfo = info
	a.snapMu.Unlock()

	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowFullscreen(a.ctx)
	runtime.WindowShow(a.ctx)
	if a.nativeHost != nil {
		a.nativeHost.ForceForeground()
	}

	return info, nil
}

// EnterRecordingBar switches the window into a compact always-on-top recording bar outside the capture region
// and shows a click-through red border around the recording region.
func (a *App) EnterRecordingBar(x, y, w, h int) {
	runtime.WindowUnfullscreen(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)

	// Show red recording region frame outside (x, y, w, h)
	if a.nativeHost != nil {
		a.nativeHost.ShowRecordBorder(x, y, w, h)
	}

	barW, barH := 360, 108
	runtime.WindowSetSize(a.ctx, barW, barH)

	bounds := screenshot.GetDisplayBounds(0)
	posX := x + (w-barW)/2
	if posX < bounds.Min.X+12 {
		posX = bounds.Min.X + 12
	}
	if posX+barW > bounds.Max.X-12 {
		posX = bounds.Max.X - barW - 12
	}

	posY := y + h + 14
	if posY+barH > bounds.Max.Y-48 {
		posY = y - barH - 14
	}
	if posY < bounds.Min.Y+12 {
		posY = bounds.Max.Y - barH - 56
		posX = bounds.Max.X - barW - 20
	}

	runtime.WindowSetPosition(a.ctx, posX, posY)
	runtime.WindowShow(a.ctx)
}

func (a *App) RestoreMainWindow() {
	a.longMu.Lock()
	if a.longSession != nil {
		a.longSession.Cancel()
		a.longSession = nil
	}
	a.longMu.Unlock()

	if a.nativeHost != nil {
		a.nativeHost.SetLongCaptureClickGuard(false)
		a.nativeHost.HideRecordBorder()
		a.nativeHost.SetOverlayWindowMode(false, false)
	}
	runtime.WindowUnfullscreen(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
	runtime.WindowSetSize(a.ctx, 600, 480)
	runtime.WindowCenter(a.ctx)
	runtime.WindowShow(a.ctx)
}

func (a *App) positionLongWindow(imgW, imgH int) {
	x, y, w, h := a.longRegion[0], a.longRegion[1], a.longRegion[2], a.longRegion[3]
	bounds := screenshot.GetDisplayBounds(0)

	// Use actual usable desktop work area (excludes Windows taskbar!) so buttons never go off-screen
	workX, workY, workW, workH := bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy()
	if a.nativeHost != nil {
		if wx, wy, ww, wh, ok := a.nativeHost.GetWorkArea(); ok && ww > 0 && wh > 0 {
			workX, workY, workW, workH = wx, wy, ww, wh
		}
	}
	workRight := workX + workW
	workBottom := workY + workH

	scale := 1.0
	if a.nativeHost != nil {
		scale = a.nativeHost.GetPrimaryScale()
	}

	// Fixed physical width (~296 logical px) scaled cleanly for current DPI
	winW := int(float64(296) * scale)
	padPx := int(float64(16) * scale)
	barPx := int(float64(50) * scale)
	minH := int(float64(140) * scale)
	topMargin := int(float64(12) * scale)
	gap := int(float64(10) * scale)

	previewH := int(float64(180) * scale)
	if imgW > 0 && imgH > 0 {
		previewH = (imgH * (winW - padPx)) / imgW
	}
	winH := previewH + barPx

	// Anchor bottom edge strictly to the selection box's bottom edge (y + h), clamped inside work area
	bottomY := y + h
	if bottomY > workBottom-6 {
		bottomY = workBottom - 6
	}

	// Place outside right of selection if room; otherwise inside bottom-right (excluded from capture)
	var posX int
	if x+w+gap+winW <= workRight-6 {
		posX = x + w + gap
	} else {
		posX = x + w - winW - int(float64(8)*scale)
		bottomY -= int(float64(8) * scale)
	}

	// Grow upward from bottomY until near the top of the screen; cap there so image scales down
	maxH := bottomY - (workY + topMargin)
	if maxH < minH {
		maxH = minH
	}
	if winH > maxH {
		winH = maxH
	}
	if winH < minH {
		winH = minH
	}

	posY := bottomY - winH
	if posY < workY+topMargin {
		posY = workY + topMargin
		if posY+winH > workBottom-6 {
			winH = workBottom - 6 - posY
		}
	}
	if posX < workX+6 {
		posX = workX + 6
	}
	if posX+winW > workRight-6 {
		posX = workRight - winW - 6
	}

	if a.nativeHost != nil && a.nativeHost.SetOverlayWindowBounds(posX, posY, winW, winH) {
		return
	}
	runtime.WindowSetSize(a.ctx, winW, winH)
	runtime.WindowSetPosition(a.ctx, posX, posY)
}

func (a *App) StartLongCapture(x, y, w, h int) error {
	runtime.WindowUnfullscreen(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)

	if a.nativeHost != nil {
		a.nativeHost.ShowRecordBorder(x, y, w, h)
	}

	a.longMu.Lock()
	a.longRegion = [4]int{x, y, w, h}
	a.longMu.Unlock()

	runtime.WindowShow(a.ctx)
	// Strip titlebar/buttons, exclude from capture, and block external clicks (allowing scroll wheel)
	if a.nativeHost != nil {
		a.nativeHost.SetOverlayWindowMode(true, true)
		a.nativeHost.SetLongCaptureClickGuard(true)
	}
	a.positionLongWindow(w, h)
	time.Sleep(120 * time.Millisecond)

	sess, err := startLongCaptureSession(x, y, w, h)
	if err != nil {
		a.RestoreMainWindow()
		return err
	}
	a.longMu.Lock()
	if a.longSession != nil {
		a.longSession.Cancel()
	}
	a.longSession = sess
	a.longMu.Unlock()
	return nil
}

// ResizeLongCapturePreview dynamically adjusts the preview window height to match the stitched aspect ratio,
// keeping the bottom edge strictly aligned to the selection box bottom.
func (a *App) ResizeLongCapturePreview(imgW, imgH int) {
	if imgW <= 0 || imgH <= 0 {
		return
	}
	a.positionLongWindow(imgW, imgH)
}

// EditLongCapture stops stitching, stores the stitched PNG as the active snapshot,
// and opens the fullscreen editor so the user can annotate (box/arrow/text) the long screenshot.
func (a *App) EditLongCapture() (ScreenSnapshotInfo, error) {
	a.longMu.Lock()
	sess := a.longSession
	a.longSession = nil
	a.longMu.Unlock()

	if a.nativeHost != nil {
		a.nativeHost.SetLongCaptureClickGuard(false)
		a.nativeHost.HideRecordBorder()
		a.nativeHost.SetOverlayWindowMode(false, false)
	}
	if sess == nil {
		return ScreenSnapshotInfo{}, fmt.Errorf("no active long capture")
	}

	st := sess.Status()
	pngData, err := sess.StopAndEncodePNG()
	if err != nil {
		return ScreenSnapshotInfo{}, err
	}

	info := ScreenSnapshotInfo{
		Width:  st.Width,
		Height: st.Height,
		Token:  strconv.FormatInt(time.Now().UnixNano(), 10),
	}

	a.snapMu.Lock()
	a.snapshotPNG = pngData
	a.snapshotInfo = info
	a.snapMu.Unlock()

	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowFullscreen(a.ctx)
	runtime.WindowShow(a.ctx)
	if a.nativeHost != nil {
		a.nativeHost.ForceForeground()
	}

	return info, nil
}

func (a *App) GetLongCaptureStatus() LongCaptureStatus {
	a.longMu.Lock()
	sess := a.longSession
	a.longMu.Unlock()
	if sess == nil {
		return LongCaptureStatus{}
	}
	return sess.Status()
}

// FinishLongCapture finalizes the long screenshot.
// mode: "copy" | "save" | "copy_save"
func (a *App) FinishLongCapture(mode string) (string, error) {
	a.longMu.Lock()
	sess := a.longSession
	a.longSession = nil
	a.longMu.Unlock()

	if a.nativeHost != nil {
		a.nativeHost.SetLongCaptureClickGuard(false)
		a.nativeHost.HideRecordBorder()
	}
	if sess == nil {
		return "", fmt.Errorf("no active long capture")
	}

	pngData, err := sess.StopAndEncodePNG()
	if err != nil {
		return "", err
	}

	var fullPath string
	if mode == "save" || mode == "copy_save" {
		a.mu.RLock()
		dir := a.cfg.SaveDir
		a.mu.RUnlock()
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", err
		}
		filename := fmt.Sprintf("SnapRec_Long_%s.png", time.Now().Format("20060102_150405"))
		fullPath = filepath.Join(dir, filename)
		if err := os.WriteFile(fullPath, pngData, 0644); err != nil {
			return "", err
		}
	}

	if mode == "copy" || mode == "copy_save" {
		if err := platform.CopyPNGToClipboard(pngData); err != nil && mode == "copy" {
			return "", err
		}
	}

	return fullPath, nil
}

func (a *App) CancelLongCapture() {
	a.RestoreMainWindow()
}

func (a *App) startLocalServer() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	a.serverPort = ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/api/snapshot", a.handleSnapshot)
	mux.HandleFunc("/api/long-preview", a.handleLongPreview)
	mux.HandleFunc("/api/save-image", a.handleSaveImage)
	mux.HandleFunc("/api/copy-image", a.handleCopyImage)
	mux.HandleFunc("/api/save-video", a.handleSaveVideo)
	mux.HandleFunc("/ws/record", a.handleRecordWS)

	a.httpServer = &http.Server{Handler: withCORS(mux)}
	go func() {
		_ = a.httpServer.Serve(ln)
	}()
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	a.snapMu.RLock()
	data := a.snapshotPNG
	a.snapMu.RUnlock()
	if len(data) == 0 {
		http.Error(w, "no snapshot", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (a *App) handleLongPreview(w http.ResponseWriter, r *http.Request) {
	a.longMu.Lock()
	sess := a.longSession
	a.longMu.Unlock()
	if sess == nil {
		http.Error(w, "no active session", http.StatusNotFound)
		return
	}
	data, err := sess.PreviewPNG(280)
	if err != nil || len(data) == 0 {
		http.Error(w, "preview unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (a *App) handleSaveImage(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil || len(data) == 0 {
		http.Error(w, "empty image body", http.StatusBadRequest)
		return
	}

	a.mu.RLock()
	dir := a.cfg.SaveDir
	a.mu.RUnlock()

	if err := os.MkdirAll(dir, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("SnapRec_%s.png", time.Now().Format("20060102_150405"))
	fullPath := filepath.Join(dir, filename)
	if err := os.WriteFile(fullPath, data, 0644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"path": fullPath,
		"size": len(data),
	})
}

func (a *App) handleCopyImage(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil || len(data) == 0 {
		http.Error(w, "empty image body", http.StatusBadRequest)
		return
	}
	if err := platform.CopyPNGToClipboard(data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func (a *App) handleSaveVideo(w http.ResponseWriter, r *http.Request) {
	ext := r.URL.Query().Get("ext")
	if ext != "webm" && ext != "mp4" {
		ext = "mp4"
	}

	a.mu.RLock()
	dir := a.cfg.SaveDir
	a.mu.RUnlock()

	if err := os.MkdirAll(dir, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("SnapRec_%s.%s", time.Now().Format("20060102_150405"), ext)
	fullPath := filepath.Join(dir, filename)

	f, err := os.Create(fullPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()

	n, err := io.Copy(f, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"path": fullPath,
		"size": n,
	})
}

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (a *App) handleRecordWS(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	x, _ := strconv.Atoi(q.Get("x"))
	y, _ := strconv.Atoi(q.Get("y"))
	rw, _ := strconv.Atoi(q.Get("w"))
	rh, _ := strconv.Atoi(q.Get("h"))
	fps, _ := strconv.Atoi(q.Get("fps"))

	rw = rw &^ 1
	rh = rh &^ 1
	if rw < 16 || rh < 16 {
		http.Error(w, "invalid region", http.StatusBadRequest)
		return
	}
	if fps <= 0 || fps > 60 {
		fps = 24
	}

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	var paused atomic.Bool
	var stopped atomic.Bool

	go func() {
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				stopped.Store(true)
				return
			}
			switch string(msg) {
			case "pause":
				paused.Store(true)
			case "resume":
				paused.Store(false)
			case "stop":
				stopped.Store(true)
				return
			}
		}
	}()

	interval := time.Second / time.Duration(fps)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for !stopped.Load() {
		<-ticker.C
		if stopped.Load() {
			break
		}
		if paused.Load() {
			continue
		}

		img, err := screenshot.Capture(x, y, rw, rh)
		if err != nil {
			continue
		}

		a.mu.RLock()
		showCursor := a.cfg.ShowCursor
		a.mu.RUnlock()
		if showCursor {
			platform.DrawCursorOnImage(img, x, y)
		}

		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if err := conn.WriteMessage(websocket.BinaryMessage, img.Pix); err != nil {
			break
		}
	}
}
