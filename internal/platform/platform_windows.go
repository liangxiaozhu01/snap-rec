//go:build windows

package platform

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procOpenClipboard         = user32.NewProc("OpenClipboard")
	procCloseClipboard        = user32.NewProc("CloseClipboard")
	procEmptyClipboard        = user32.NewProc("EmptyClipboard")
	procSetClipboardData      = user32.NewProc("SetClipboardData")
	procGlobalAlloc           = kernel32.NewProc("GlobalAlloc")
	procGlobalLock            = kernel32.NewProc("GlobalLock")
	procGlobalUnlock          = kernel32.NewProc("GlobalUnlock")
	procGlobalFree            = kernel32.NewProc("GlobalFree")
	procGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procRegisterHotKey        = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey      = user32.NewProc("UnregisterHotKey")
	procCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	procAppendMenuW           = user32.NewProc("AppendMenuW")
	procDestroyMenu           = user32.NewProc("DestroyMenu")
	procTrackPopupMenuEx      = user32.NewProc("TrackPopupMenuEx")
	procGetCursorPos          = user32.NewProc("GetCursorPos")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procShowWindow            = user32.NewProc("ShowWindow")
	procMoveWindow            = user32.NewProc("MoveWindow")
	procInvalidateRect        = user32.NewProc("InvalidateRect")
	procBeginPaint            = user32.NewProc("BeginPaint")
	procEndPaint              = user32.NewProc("EndPaint")
	procFillRect              = user32.NewProc("FillRect")
	procSetLayeredWindowAttrs = user32.NewProc("SetLayeredWindowAttributes")
	procCreateIconIndirect    = user32.NewProc("CreateIconIndirect")
	procDestroyIcon           = user32.NewProc("DestroyIcon")
	procGetCursorInfo         = user32.NewProc("GetCursorInfo")
	procGetIconInfo           = user32.NewProc("GetIconInfo")
	procDrawIconEx            = user32.NewProc("DrawIconEx")
	procEnumWindows           = user32.NewProc("EnumWindows")
	procIsWindowVisible       = user32.NewProc("IsWindowVisible")
	procIsIconic              = user32.NewProc("IsIconic")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procGetWindowLongW        = user32.NewProc("GetWindowLongW")
	procSetWindowLongW        = user32.NewProc("SetWindowLongW")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procSetWindowDisplayAff   = user32.NewProc("SetWindowDisplayAffinity")
	procGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procGetForegroundWindow   = user32.NewProc("GetForegroundWindow")
	procAttachThreadInput     = user32.NewProc("AttachThreadInput")
	procBringWindowToTop      = user32.NewProc("BringWindowToTop")
	procSetFocus              = user32.NewProc("SetFocus")
	procSetWindowsHookExW     = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx   = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx        = user32.NewProc("CallNextHookEx")
	procGetCurrentThreadId    = kernel32.NewProc("GetCurrentThreadId")
	procGetWindowThreadPID    = user32.NewProc("GetWindowThreadProcessId")
	procGetCurrentProcessId   = kernel32.NewProc("GetCurrentProcessId")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procShellNotifyIconW      = shell32.NewProc("Shell_NotifyIconW")
	procCreateSolidBrush      = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject          = gdi32.NewProc("DeleteObject")
	procCreateDIBSection      = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap          = gdi32.NewProc("CreateBitmap")
	procCreateCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC              = gdi32.NewProc("DeleteDC")
	procSelectObject          = gdi32.NewProc("SelectObject")
	procRegOpenKeyExW         = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW        = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW       = advapi32.NewProc("RegDeleteValueW")
	procRegCloseKey           = advapi32.NewProc("RegCloseKey")
)

const (
	cfDIB    = 8
	gmemMove = 0x0002

	wmPaint       = 0x000F
	wmNull        = 0x0000
	wmHotKey      = 0x0312
	wmLButtonUp   = 0x0202
	wmLButtonDbl  = 0x0203
	wmRButtonUp   = 0x0205
	wmApp         = 0x8000
	wmAppTray     = wmApp + 1
	wmAppHotkeys  = wmApp + 2
	wmAppShowBox   = wmApp + 3
	wmAppHideBox   = wmApp + 4
	wmAppQuitLoop  = wmApp + 5
	wmAppGuardOn   = wmApp + 6
	wmAppGuardOff  = wmApp + 7

	whMouseLL     = 14
	wmLButtonDown = 0x0201
	wmRButtonDown = 0x0204
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmXButtonDown = 0x020B
	wmXButtonUp   = 0x020C

	hotkeyIDEscape = 103
	vkEscape       = 0x1B

	wsPopup          = 0x80000000
	wsExTopmost      = 0x00000008
	wsExTransparent  = 0x00000020
	wsExToolWindow   = 0x00000080
	wsExLayered      = 0x00080000
	wsExNoActivate   = 0x08000000
	lwaColorKey      = 0x00000001
	swHide           = 0
	swShowNoActivate = 4

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nimAdd     = 0x00000000
	nimDelete  = 0x00000002

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmReturnCmd   = 0x0100
	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020

	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000

	hotkeyIDScreenshot = 101
	hotkeyIDRecord     = 102

	menuIDScreenshot = 201
	menuIDRecord     = 202
	menuIDSettings   = 203
	menuIDOpenMain   = 204
	menuIDQuit       = 205

	hkeyCurrentUser = 0x80000001
	keySetValue     = 0x0002
	regSZ           = 1
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type msllHookStruct struct {
	pt          point
	mouseData   uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type winHost struct {
	cb            Callbacks
	mu            sync.Mutex
	hostHwnd      uintptr
	borderHwnd    uintptr
	trayIcon      uintptr
	ready         chan struct{}
	borderRect    rect
	hotkeySnap    string
	hotkeyRecord  string
	savedAppHwnd  uintptr
	savedAppStyle uintptr
	mouseHook     uintptr
}

var globalWinHost *winHost

func StartHost(cb Callbacks) Host {
	h := &winHost{
		cb:           cb,
		ready:        make(chan struct{}),
		hotkeySnap:   cb.InitialSnapHK,
		hotkeyRecord: cb.InitialRecHK,
	}
	globalWinHost = h
	go h.runLoop()
	<-h.ready
	return h
}

func (h *winHost) runLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInst, _, _ := procGetModuleHandleW.Call(0)

	hostClass, _ := syscall.UTF16PtrFromString("SnapRecNativeHostClass")
	wcHost := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(hostWndProc),
		hInstance:     hInst,
		lpszClassName: hostClass,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcHost)))

	borderClass, _ := syscall.UTF16PtrFromString("SnapRecRecordBorderClass")
	wcBorder := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(borderWndProc),
		hInstance:     hInst,
		lpszClassName: borderClass,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcBorder)))

	title, _ := syscall.UTF16PtrFromString("SnapRecHost")
	hwnd, _, _ := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(hostClass)), uintptr(unsafe.Pointer(title)),
		0, 0, 0, 0, 0, 0, 0, hInst, 0,
	)
	h.hostHwnd = hwnd

	borderTitle, _ := syscall.UTF16PtrFromString("SnapRecBorder")
	bHwnd, _, _ := procCreateWindowExW.Call(
		wsExLayered|wsExTransparent|wsExTopmost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(borderClass)), uintptr(unsafe.Pointer(borderTitle)),
		wsPopup, 0, 0, 100, 100, 0, 0, hInst, 0,
	)
	h.borderHwnd = bHwnd
	procSetLayeredWindowAttrs.Call(bHwnd, 0x00FF00FF, 0, lwaColorKey)

	h.trayIcon = createTrayIcon()
	h.addTrayIcon()
	h.registerHotkeysOnThread()
	close(h.ready)

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	h.unregisterHotkeysOnThread()
	h.disableClickGuardOnThread()
	h.removeTrayIcon()
	if h.trayIcon != 0 {
		procDestroyIcon.Call(h.trayIcon)
	}
	if h.borderHwnd != 0 {
		procDestroyWindow.Call(h.borderHwnd)
	}
	if h.hostHwnd != 0 {
		procDestroyWindow.Call(h.hostHwnd)
	}
}

func (h *winHost) Stop() {
	if h == nil || h.hostHwnd == 0 {
		return
	}
	procPostMessageW.Call(h.hostHwnd, wmAppQuitLoop, 0, 0)
}

func (h *winHost) UpdateHotkeys(snapKey, recordKey string) {
	if h == nil || h.hostHwnd == 0 {
		return
	}
	h.mu.Lock()
	h.hotkeySnap = snapKey
	h.hotkeyRecord = recordKey
	h.mu.Unlock()
	procPostMessageW.Call(h.hostHwnd, wmAppHotkeys, 0, 0)
}

func (h *winHost) ShowRecordBorder(x, y, w, hgt int) {
	if h == nil || h.hostHwnd == 0 {
		return
	}
	const pad = 3
	h.mu.Lock()
	h.borderRect = rect{
		Left:   int32(x - pad),
		Top:    int32(y - pad),
		Right:  int32(x + w + pad),
		Bottom: int32(y + hgt + pad),
	}
	h.mu.Unlock()
	procPostMessageW.Call(h.hostHwnd, wmAppShowBox, 0, 0)
}

func (h *winHost) HideRecordBorder() {
	if h == nil || h.hostHwnd == 0 {
		return
	}
	procPostMessageW.Call(h.hostHwnd, wmAppHideBox, 0, 0)
}

func (h *winHost) SetLongCaptureClickGuard(enabled bool) {
	if h == nil || h.hostHwnd == 0 {
		return
	}
	if enabled {
		procPostMessageW.Call(h.hostHwnd, wmAppGuardOn, 0, 0)
	} else {
		procPostMessageW.Call(h.hostHwnd, wmAppGuardOff, 0, 0)
	}
}

func (h *winHost) enableClickGuardOnThread() {
	if h.mouseHook == 0 {
		hInst, _, _ := procGetModuleHandleW.Call(0)
		hook, _, _ := procSetWindowsHookExW.Call(whMouseLL, syscall.NewCallback(longCaptureMouseProc), hInst, 0)
		h.mouseHook = hook
	}
	procRegisterHotKey.Call(h.hostHwnd, hotkeyIDEscape, modNoRepeat, vkEscape)
}

func (h *winHost) disableClickGuardOnThread() {
	if h.mouseHook != 0 {
		procUnhookWindowsHookEx.Call(h.mouseHook)
		h.mouseHook = 0
	}
	procUnregisterHotKey.Call(h.hostHwnd, hotkeyIDEscape)
}

func longCaptureMouseProc(nCode int32, wParam uintptr, lParam uintptr) uintptr {
	h := globalWinHost
	if nCode >= 0 && h != nil && h.mouseHook != 0 {
		switch wParam {
		case wmLButtonDown, wmLButtonUp, wmRButtonDown, wmRButtonUp, wmMButtonDown, wmMButtonUp, wmXButtonDown, wmXButtonUp:
			ms := (*msllHookStruct)(unsafe.Pointer(lParam))
			h.mu.Lock()
			appHwnd := h.savedAppHwnd
			h.mu.Unlock()
			if appHwnd != 0 {
				var r rect
				if ok, _, _ := procGetWindowRect.Call(appHwnd, uintptr(unsafe.Pointer(&r))); ok != 0 {
					// Allow clicks inside our own preview/control window; block all other clicks!
					if ms.pt.X >= r.Left && ms.pt.X <= r.Right && ms.pt.Y >= r.Top && ms.pt.Y <= r.Bottom {
						ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
						return ret
					}
				}
			}
			return 1 // Swallow click outside preview window (mouse wheel still scrolls!)
		}
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

func (h *winHost) findMainAppWindow() uintptr {
	selfPID, _, _ := procGetCurrentProcessId.Call()
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, lParam uintptr) uintptr {
		if hwnd == h.hostHwnd || hwnd == h.borderHwnd {
			return 1
		}
		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if uintptr(pid) != selfPID {
			return 1
		}
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		var r rect
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		if r.Right-r.Left > 100 && r.Bottom-r.Top > 50 {
			found = hwnd
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}

// SetOverlayWindowMode strips/restores the Wails window chrome (titlebar/buttons)
// and toggles WDA_EXCLUDEFROMCAPTURE so the preview window is invisible to screen capture.
func (h *winHost) SetOverlayWindowMode(frameless bool, excludeFromCapture bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	hwnd := h.savedAppHwnd
	if hwnd == 0 {
		hwnd = h.findMainAppWindow()
		if hwnd != 0 {
			h.savedAppHwnd = hwnd
		}
	}
	h.mu.Unlock()
	if hwnd == 0 {
		return
	}

	// GWL_STYLE = -16
	gwlStyle := ^uintptr(15)
	const (
		wsCaption     = 0x00C00000
		wsThickFrame  = 0x00040000
		wsSysMenu     = 0x00080000
		wsMinimizeBox = 0x00020000
		wsMaximizeBox = 0x00010000
		chromeMask    = wsCaption | wsThickFrame | wsSysMenu | wsMinimizeBox | wsMaximizeBox

		swpNoSize       = 0x0001
		swpNoMove       = 0x0002
		swpNoZOrder     = 0x0004
		swpNoActivate   = 0x0010
		swpFrameChanged = 0x0020

		wdaNone               = 0x00000000
		wdaExcludeFromCapture = 0x00000011
	)

	h.mu.Lock()
	if frameless {
		curStyle, _, _ := procGetWindowLongW.Call(hwnd, gwlStyle)
		if h.savedAppStyle == 0 {
			h.savedAppStyle = curStyle
		}
		newStyle := curStyle &^ chromeMask
		procSetWindowLongW.Call(hwnd, gwlStyle, newStyle)
	} else if h.savedAppStyle != 0 {
		procSetWindowLongW.Call(hwnd, gwlStyle, h.savedAppStyle)
		h.savedAppStyle = 0
	}
	h.mu.Unlock()

	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)

	if excludeFromCapture {
		procSetWindowDisplayAff.Call(hwnd, wdaExcludeFromCapture)
	} else {
		procSetWindowDisplayAff.Call(hwnd, wdaNone)
	}
}

// SetOverlayWindowBounds positions and sizes the main Wails window in exact physical screen pixels,
// matching the coordinate space of screenshot capture and the red recording border.
func (h *winHost) SetOverlayWindowBounds(x, y, w, hgt int) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	hwnd := h.savedAppHwnd
	if hwnd == 0 {
		hwnd = h.findMainAppWindow()
		if hwnd != 0 {
			h.savedAppHwnd = hwnd
		}
	}
	h.mu.Unlock()
	if hwnd == 0 {
		return false
	}
	hwndTopmost := ^uintptr(0) // HWND_TOPMOST = -1
	const (
		swpNoActivate = 0x0010
		swpShowWindow = 0x0040
	)
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(hgt), swpNoActivate|swpShowWindow)
	return true
}

// GetWorkArea returns the usable primary monitor area (excluding taskbar) in physical pixels.
func (h *winHost) GetWorkArea() (int, int, int, int, bool) {
	const spiGetWorkArea = 0x0030
	var r rect
	ok, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	if ok == 0 {
		return 0, 0, 0, 0, false
	}
	return int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top), true
}

func (h *winHost) GetPrimaryScale() float64 {
	if h == nil {
		return 1.0
	}
	h.mu.Lock()
	hwnd := h.savedAppHwnd
	if hwnd == 0 {
		hwnd = h.findMainAppWindow()
	}
	h.mu.Unlock()
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(hwnd)
		if dpi >= 96 && dpi <= 480 {
			return float64(dpi) / 96.0
		}
	}
	return 1.0
}

// ForceForeground ensures the Wails overlay window receives keyboard focus immediately
// (even when triggered from a global hotkey or system tray) so ESC always works.
func (h *winHost) ForceForeground() {
	if h == nil {
		return
	}
	h.mu.Lock()
	hwnd := h.savedAppHwnd
	if hwnd == 0 {
		hwnd = h.findMainAppWindow()
		if hwnd != 0 {
			h.savedAppHwnd = hwnd
		}
	}
	h.mu.Unlock()
	if hwnd == 0 {
		return
	}

	fgHwnd, _, _ := procGetForegroundWindow.Call()
	curTid, _, _ := procGetCurrentThreadId.Call()
	var fgTid uintptr
	if fgHwnd != 0 {
		fgTid, _, _ = procGetWindowThreadPID.Call(fgHwnd, 0)
	}
	targetTid, _, _ := procGetWindowThreadPID.Call(hwnd, 0)

	if fgTid != 0 && fgTid != curTid {
		procAttachThreadInput.Call(curTid, fgTid, 1)
	}
	if targetTid != 0 && targetTid != curTid {
		procAttachThreadInput.Call(curTid, targetTid, 1)
	}

	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	procSetFocus.Call(hwnd)

	if fgTid != 0 && fgTid != curTid {
		procAttachThreadInput.Call(curTid, fgTid, 0)
	}
	if targetTid != 0 && targetTid != curTid {
		procAttachThreadInput.Call(curTid, targetTid, 0)
	}
}

func (h *winHost) addTrayIcon() {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = h.hostHwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmAppTray
	nid.hIcon = h.trayIcon
	tip, _ := syscall.UTF16FromString("SnapRec")
	copy(nid.szTip[:], tip)
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (h *winHost) removeTrayIcon() {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = h.hostHwnd
	nid.uID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (h *winHost) unregisterHotkeysOnThread() {
	procUnregisterHotKey.Call(h.hostHwnd, hotkeyIDScreenshot)
	procUnregisterHotKey.Call(h.hostHwnd, hotkeyIDRecord)
}

func (h *winHost) registerHotkeysOnThread() {
	h.unregisterHotkeysOnThread()
	h.mu.Lock()
	snapStr := h.hotkeySnap
	recStr := h.hotkeyRecord
	h.mu.Unlock()

	if mods, vk, ok := parseWinHotkey(snapStr); ok {
		procRegisterHotKey.Call(h.hostHwnd, hotkeyIDScreenshot, uintptr(mods|modNoRepeat), uintptr(vk))
	}
	if mods, vk, ok := parseWinHotkey(recStr); ok {
		procRegisterHotKey.Call(h.hostHwnd, hotkeyIDRecord, uintptr(mods|modNoRepeat), uintptr(vk))
	}
}

func (h *winHost) showTrayMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	isZH := strings.HasPrefix(strings.ToLower(h.cb.GetLanguage()), "zh")
	lblShot, lblRec, lblSet, lblMain, lblQuit := "Region Screenshot", "Region Record", "Settings", "Open Main Window", "Quit"
	if isZH {
		lblShot, lblRec, lblSet, lblMain, lblQuit = "区域截屏", "区域录屏", "设置", "打开主界面", "退出"
	}

	appendMenu := func(id uintptr, label string) {
		p, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(menu, mfString, id, uintptr(unsafe.Pointer(p)))
	}

	appendMenu(menuIDScreenshot, lblShot)
	appendMenu(menuIDRecord, lblRec)
	appendMenu(menuIDSettings, lblSet)
	appendMenu(menuIDOpenMain, lblMain)
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenu(menuIDQuit, lblQuit)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(h.hostHwnd)

	cmd, _, _ := procTrackPopupMenuEx.Call(
		menu, tpmReturnCmd|tpmRightButton|tpmBottomAlign,
		uintptr(pt.X), uintptr(pt.Y), h.hostHwnd, 0,
	)
	procPostMessageW.Call(h.hostHwnd, wmNull, 0, 0)

	switch cmd {
	case menuIDScreenshot:
		go h.cb.OnAction("screenshot")
	case menuIDRecord:
		go h.cb.OnAction("record")
	case menuIDSettings:
		go h.cb.OnAction("settings")
	case menuIDOpenMain:
		go h.cb.OnAction("home")
	case menuIDQuit:
		go h.cb.OnQuit()
	}
}

func hostWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	h := globalWinHost
	switch uMsg {
	case wmAppTray:
		switch lParam {
		case wmRButtonUp:
			h.showTrayMenu()
		case wmLButtonUp, wmLButtonDbl:
			go h.cb.OnAction("home")
		}
		return 0
	case wmHotKey:
		switch wParam {
		case hotkeyIDScreenshot:
			go h.cb.OnAction("screenshot")
		case hotkeyIDRecord:
			go h.cb.OnAction("record")
		case hotkeyIDEscape:
			go h.cb.OnAction("cancel-long")
		}
		return 0
	case wmAppGuardOn:
		h.enableClickGuardOnThread()
		return 0
	case wmAppGuardOff:
		h.disableClickGuardOnThread()
		return 0
	case wmAppHotkeys:
		h.registerHotkeysOnThread()
		return 0
	case wmAppShowBox:
		h.mu.Lock()
		r := h.borderRect
		h.mu.Unlock()
		w, hgt := r.Right-r.Left, r.Bottom-r.Top
		if w > 0 && hgt > 0 {
			procMoveWindow.Call(h.borderHwnd, uintptr(r.Left), uintptr(r.Top), uintptr(w), uintptr(hgt), 1)
			procShowWindow.Call(h.borderHwnd, swShowNoActivate)
			procInvalidateRect.Call(h.borderHwnd, 0, 1)
		}
		return 0
	case wmAppHideBox:
		procShowWindow.Call(h.borderHwnd, swHide)
		return 0
	case wmAppQuitLoop:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return ret
}

func borderWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	if uMsg == wmPaint {
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

		keyBrush, _, _ := procCreateSolidBrush.Call(0x00FF00FF)
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&ps.rcPaint)), keyBrush)
		procDeleteObject.Call(keyBrush)

		const t = 3
		w := ps.rcPaint.Right - ps.rcPaint.Left
		h := ps.rcPaint.Bottom - ps.rcPaint.Top
		redBrush, _, _ := procCreateSolidBrush.Call(0x004444EF)

		topR := rect{0, 0, w, t}
		botR := rect{0, h - t, w, h}
		leftR := rect{0, 0, t, h}
		rightR := rect{w - t, 0, w, h}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&topR)), redBrush)
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&botR)), redBrush)
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&leftR)), redBrush)
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rightR)), redBrush)
		procDeleteObject.Call(redBrush)

		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return ret
}

func createTrayIcon() uintptr {
	img, err := png.Decode(bytes.NewReader(TrayIconPNG))
	if err != nil {
		return 0
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 0
	}

	var bih bitmapInfoHeader
	bih.biSize = uint32(unsafe.Sizeof(bih))
	bih.biWidth = int32(w)
	bih.biHeight = -int32(h)
	bih.biPlanes = 1
	bih.biBitCount = 32

	var bits unsafe.Pointer
	hColor, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bih)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hColor == 0 || bits == nil {
		return 0
	}
	defer procDeleteObject.Call(hColor)

	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(b)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				rgba.Set(b.Min.X+x, b.Min.Y+y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	}

	pixels := unsafe.Slice((*byte)(bits), w*h*4)
	for y := 0; y < h; y++ {
		row := y * rgba.Stride
		for x := 0; x < w; x++ {
			sp := row + x*4
			dp := (y*w + x) * 4
			pixels[dp+0] = rgba.Pix[sp+2]
			pixels[dp+1] = rgba.Pix[sp+1]
			pixels[dp+2] = rgba.Pix[sp+0]
			pixels[dp+3] = rgba.Pix[sp+3]
		}
	}

	hMask, _, _ := procCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	if hMask == 0 {
		return 0
	}
	defer procDeleteObject.Call(hMask)

	ii := iconInfo{fIcon: 1, hbmMask: hMask, hbmColor: hColor}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return icon
}

func parseWinHotkey(s string) (uint32, uint32, bool) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(s)), "+")
	var mods, vk uint32
	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch p {
		case "CTRL", "CONTROL":
			mods |= modControl
		case "SHIFT":
			mods |= modShift
		case "ALT":
			mods |= modAlt
		case "WIN", "META", "SUPER", "CMD":
			mods |= modWin
		default:
			if len(p) == 1 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= '0' && p[0] <= '9')) {
				vk = uint32(p[0])
			} else if strings.HasPrefix(p, "F") && len(p) >= 2 {
				var fn int
				if _, err := fmt.Sscanf(p, "F%d", &fn); err == nil && fn >= 1 && fn <= 12 {
					vk = uint32(0x70 + fn - 1)
				}
			}
		}
	}
	if vk == 0 {
		return 0, 0, false
	}
	return mods, vk, true
}

func SetAutoStart(enabled bool) error {
	subKey, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Run`)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return fmt.Errorf("RegOpenKeyExW failed: %d", r)
	}
	defer procRegCloseKey.Call(hKey)

	valName, _ := syscall.UTF16PtrFromString("SnapRec")
	if !enabled {
		procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := fmt.Sprintf(`"%s" --minimized`, exePath)
	valUTF16, _ := syscall.UTF16FromString(cmd)
	byteLen := uint32(len(valUTF16) * 2)
	r, _, _ = procRegSetValueExW.Call(
		hKey, uintptr(unsafe.Pointer(valName)), 0, regSZ,
		uintptr(unsafe.Pointer(&valUTF16[0])), uintptr(byteLen),
	)
	if r != 0 {
		return fmt.Errorf("RegSetValueExW failed: %d", r)
	}
	return nil
}

func CopyPNGToClipboard(pngData []byte) error {
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return fmt.Errorf("decode png: %w", err)
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return fmt.Errorf("invalid image dimensions")
	}

	const headerSize = 40
	pixelBytes := w * h * 4
	totalSize := headerSize + pixelBytes

	buf := make([]byte, totalSize)
	binary.LittleEndian.PutUint32(buf[0:4], headerSize)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(w))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(h))
	binary.LittleEndian.PutUint16(buf[12:14], 1)
	binary.LittleEndian.PutUint16(buf[14:16], 32)
	binary.LittleEndian.PutUint32(buf[16:20], 0)
	binary.LittleEndian.PutUint32(buf[20:24], uint32(pixelBytes))

	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(bounds)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				rgba.Set(bounds.Min.X+x, bounds.Min.Y+y, img.At(bounds.Min.X+x, bounds.Min.Y+y))
			}
		}
	}

	dst := headerSize
	for y := h - 1; y >= 0; y-- {
		rowOffset := y * rgba.Stride
		for x := 0; x < w; x++ {
			p := rowOffset + x*4
			buf[dst+0] = rgba.Pix[p+2]
			buf[dst+1] = rgba.Pix[p+1]
			buf[dst+2] = rgba.Pix[p+0]
			buf[dst+3] = rgba.Pix[p+3]
			dst += 4
		}
	}

	r, _, err := procOpenClipboard.Call(0)
	if r == 0 {
		return fmt.Errorf("OpenClipboard failed: %v", err)
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()

	hMem, _, err := procGlobalAlloc.Call(gmemMove, uintptr(totalSize))
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed: %v", err)
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed: %v", err)
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(ptr)), totalSize), buf)
	procGlobalUnlock.Call(hMem)

	res, _, err := procSetClipboardData.Call(cfDIB, hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData failed: %v", err)
	}
	return nil
}

func OpenFolder(dir string) error {
	return exec.Command("explorer.exe", dir).Start()
}

type cursorInfo struct {
	cbSize      uint32
	flags       uint32
	hCursor     uintptr
	ptScreenPos point
}

// DrawCursorOnImage draws the real current Windows system cursor (preserving exact theme, color,
// shape such as I-beam/hand/resize, and XOR inversion) onto the captured region RGBA image.
func DrawCursorOnImage(img *image.RGBA, originX, originY int) {
	if img == nil {
		return
	}
	var ci cursorInfo
	ci.cbSize = uint32(unsafe.Sizeof(ci))
	r, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci)))
	if r == 0 || (ci.flags&1) == 0 || ci.hCursor == 0 {
		return
	}

	var ii iconInfo
	var hotX, hotY int
	if ok, _, _ := procGetIconInfo.Call(ci.hCursor, uintptr(unsafe.Pointer(&ii))); ok != 0 {
		hotX = int(ii.xHotspot)
		hotY = int(ii.yHotspot)
		if ii.hbmMask != 0 {
			procDeleteObject.Call(ii.hbmMask)
		}
		if ii.hbmColor != 0 {
			procDeleteObject.Call(ii.hbmColor)
		}
	}

	b := img.Bounds()
	imgW, imgH := b.Dx(), b.Dy()
	drawX := int(ci.ptScreenPos.X) - hotX - originX
	drawY := int(ci.ptScreenPos.Y) - hotY - originY

	const patchSize = 96
	if drawX+patchSize <= 0 || drawY+patchSize <= 0 || drawX >= imgW || drawY >= imgH {
		return
	}

	var bih bitmapInfoHeader
	bih.biSize = uint32(unsafe.Sizeof(bih))
	bih.biWidth = patchSize
	bih.biHeight = -patchSize // top-down
	bih.biPlanes = 1
	bih.biBitCount = 32

	var bits unsafe.Pointer
	hBmp, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bih)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hBmp == 0 || bits == nil {
		return
	}
	defer procDeleteObject.Call(hBmp)

	memDC, _, _ := procCreateCompatibleDC.Call(0)
	if memDC == 0 {
		return
	}
	defer procDeleteDC.Call(memDC)

	oldObj, _, _ := procSelectObject.Call(memDC, hBmp)
	defer procSelectObject.Call(memDC, oldObj)

	patch := unsafe.Slice((*byte)(bits), patchSize*patchSize*4)

	// Copy background pixels from img into the offscreen DIB (RGBA -> BGRA)
	for py := 0; py < patchSize; py++ {
		sy := drawY + py
		if sy < 0 || sy >= imgH {
			continue
		}
		srcRow := sy * img.Stride
		dstRow := py * patchSize * 4
		for px := 0; px < patchSize; px++ {
			sx := drawX + px
			if sx < 0 || sx >= imgW {
				continue
			}
			sp := srcRow + sx*4
			dp := dstRow + px*4
			patch[dp+0] = img.Pix[sp+2] // B
			patch[dp+1] = img.Pix[sp+1] // G
			patch[dp+2] = img.Pix[sp+0] // R
			patch[dp+3] = 255
		}
	}

	// Render real Windows cursor onto the offscreen patch (DI_NORMAL = 0x0003)
	procDrawIconEx.Call(memDC, 0, 0, ci.hCursor, 0, 0, 0, 0, 0x0003)

	// Copy composited pixels back into img (BGRA -> RGBA)
	for py := 0; py < patchSize; py++ {
		sy := drawY + py
		if sy < 0 || sy >= imgH {
			continue
		}
		dstRow := sy * img.Stride
		srcRow := py * patchSize * 4
		for px := 0; px < patchSize; px++ {
			sx := drawX + px
			if sx < 0 || sx >= imgW {
				continue
			}
			sp := srcRow + px*4
			dp := dstRow + sx*4
			img.Pix[dp+0] = patch[sp+2] // R
			img.Pix[dp+1] = patch[sp+1] // G
			img.Pix[dp+2] = patch[sp+0] // B
			img.Pix[dp+3] = 255
		}
	}
}

// GetVisibleWindows returns visible top-level windows in front-to-back Z-order,
// clamped to the given display bounds (ox, oy, ow, oh).
func GetVisibleWindows(ox, oy, ow, oh int) []WindowRect {
	selfPID, _, _ := procGetCurrentProcessId.Call()
	var results []WindowRect

	cb := syscall.NewCallback(func(hwnd uintptr, lParam uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		iconic, _, _ := procIsIconic.Call(hwnd)
		if iconic != 0 {
			return 1
		}

		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if uintptr(pid) == selfPID {
			return 1
		}

		// Skip tool windows (GWL_EXSTYLE = -20)
		gwlExStyle := ^uintptr(19) // -20
		exStyle, _, _ := procGetWindowLongW.Call(hwnd, gwlExStyle)
		if (exStyle & wsExToolWindow) != 0 {
			return 1
		}

		// Skip cloaked UWP / other-desktop windows (DWMWA_CLOAKED = 14)
		var cloaked uint32
		if hr, _, _ := procDwmGetWindowAttribute.Call(hwnd, 14, uintptr(unsafe.Pointer(&cloaked)), 4); hr == 0 && cloaked != 0 {
			return 1
		}

		// Prefer DWM extended frame bounds (excludes invisible Win10 shadow margins)
		var r rect
		if hr, _, _ := procDwmGetWindowAttribute.Call(hwnd, 9, uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Sizeof(r))); hr != 0 {
			if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
				return 1
			}
		}

		// Clamp to display bounds
		x1 := int(r.Left)
		y1 := int(r.Top)
		x2 := int(r.Right)
		y2 := int(r.Bottom)
		if x1 < ox {
			x1 = ox
		}
		if y1 < oy {
			y1 = oy
		}
		if x2 > ox+ow {
			x2 = ox + ow
		}
		if y2 > oy+oh {
			y2 = oy + oh
		}

		w := x2 - x1
		h := y2 - y1
		if w < 48 || h < 48 {
			return 1
		}
		// Skip full-desktop shell background windows (e.g., Program Manager)
		if x1 == ox && y1 == oy && w == ow && h == oh && len(results) > 0 {
			return 1
		}

		results = append(results, WindowRect{X: x1, Y: y1, W: w, H: h})
		return 1
	})

	procEnumWindows.Call(cb, 0)
	return results
}
