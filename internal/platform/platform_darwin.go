//go:build darwin

package platform

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#include "platform_darwin.h"
*/
import "C"

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"
)

type darwinHost struct {
	cb Callbacks
}

var globalDarwinHost *darwinHost

//export goSnapRecDarwinAction
func goSnapRecDarwinAction(actionId C.int) {
	h := globalDarwinHost
	if h == nil {
		return
	}
	switch int(actionId) {
	case 1:
		go h.cb.OnAction("screenshot")
	case 2:
		go h.cb.OnAction("record")
	case 3:
		go h.cb.OnAction("settings")
	case 4:
		go h.cb.OnAction("home")
	case 5:
		go h.cb.OnQuit()
	}
}

//export goSnapRecDarwinIsZH
func goSnapRecDarwinIsZH() C.int {
	h := globalDarwinHost
	if h != nil && h.cb.GetLanguage != nil {
		if strings.HasPrefix(strings.ToLower(h.cb.GetLanguage()), "zh") {
			return 1
		}
	}
	return 0
}

func StartHost(cb Callbacks) Host {
	h := &darwinHost{cb: cb}
	globalDarwinHost = h
	var ptr unsafe.Pointer
	if len(TrayIconPNG) > 0 {
		ptr = unsafe.Pointer(&TrayIconPNG[0])
	}
	C.srInitTrayAndHotkeys(ptr, C.int(len(TrayIconPNG)))
	h.UpdateHotkeys(cb.InitialSnapHK, cb.InitialRecHK)
	return h
}

func (h *darwinHost) UpdateHotkeys(snapKey, recordKey string) {
	sm, sc, sok := parseDarwinHotkey(snapKey)
	rm, rc, rok := parseDarwinHotkey(recordKey)
	sFlag, rFlag := C.int(0), C.int(0)
	if sok {
		sFlag = 1
	}
	if rok {
		rFlag = 1
	}
	C.srUpdateHotkeys(C.uint(sm), C.uint(sc), sFlag, C.uint(rm), C.uint(rc), rFlag)
}

func (h *darwinHost) ShowRecordBorder(x, y, w, hgt int) {
	C.srShowRecordBorder(C.int(x), C.int(y), C.int(w), C.int(hgt))
}

func (h *darwinHost) HideRecordBorder() {
	C.srHideRecordBorder()
}

func (h *darwinHost) SetOverlayWindowMode(frameless bool, excludeFromCapture bool) {
	f, e := C.int(0), C.int(0)
	if frameless {
		f = 1
	}
	if excludeFromCapture {
		e = 1
	}
	C.srSetOverlayWindowMode(f, e)
}

func (h *darwinHost) SetOverlayWindowBounds(x, y, w, hgt int) bool {
	C.srSetOverlayWindowBounds(C.int(x), C.int(y), C.int(w), C.int(hgt))
	return true
}

func (h *darwinHost) SetLongCaptureClickGuard(enabled bool) {}

func (h *darwinHost) GetWorkArea() (int, int, int, int, bool) {
	return 0, 0, 0, 0, false
}

func (h *darwinHost) GetPrimaryScale() float64 {
	return 1.0
}

func (h *darwinHost) ForceForeground() {
	C.srForceForeground()
}

func (h *darwinHost) Stop() {
	C.srStopAll()
}

// SetAutoStart manages a macOS LaunchAgent plist in ~/Library/LaunchAgents/.
func SetAutoStart(enabled bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	agentsDir := filepath.Join(home, "Library", "LaunchAgents")
	plistPath := filepath.Join(agentsDir, "com.snaprec.app.plist")

	if !enabled {
		_ = os.Remove(plistPath)
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(agentsDir, 0755); err != nil {
		return err
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.snaprec.app</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>--minimized</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`, exePath)
	return os.WriteFile(plistPath, []byte(plist), 0644)
}

func CopyPNGToClipboard(pngData []byte) error {
	if len(pngData) == 0 {
		return fmt.Errorf("empty png")
	}
	if C.srCopyPNGClipboard(unsafe.Pointer(&pngData[0]), C.int(len(pngData))) == 0 {
		return fmt.Errorf("NSPasteboard copy failed")
	}
	return nil
}

func OpenFolder(dir string) error {
	return exec.Command("open", dir).Start()
}

func DrawCursorOnImage(img *image.RGBA, originX, originY int) {
	var cx, cy C.int
	if C.srGetCursorPos(&cx, &cy) == 0 {
		return
	}
	DrawPointerSprite(img, int(cx)-originX, int(cy)-originY)
}

func GetVisibleWindows(ox, oy, ow, oh int) []WindowRect {
	const maxWins = 128
	buf := make([]C.SRWinRect, maxWins)
	n := int(C.srGetVisibleWindows(&buf[0], maxWins, C.int(os.Getpid())))
	res := make([]WindowRect, 0, n)
	for i := 0; i < n; i++ {
		x1 := int(buf[i].x)
		y1 := int(buf[i].y)
		x2 := x1 + int(buf[i].w)
		y2 := y1 + int(buf[i].h)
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
		if x2-x1 >= 48 && y2-y1 >= 48 {
			res = append(res, WindowRect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1})
		}
	}
	return res
}

func parseDarwinHotkey(s string) (uint32, uint32, bool) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(s)), "+")
	var mods uint32
	var keyCode uint32
	foundKey := false

	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch p {
		case "CTRL", "CONTROL":
			mods |= uint32(C.srCarbonCtrlMask())
		case "SHIFT":
			mods |= uint32(C.srCarbonShiftMask())
		case "ALT", "OPTION":
			mods |= uint32(C.srCarbonOptionMask())
		case "CMD", "META", "SUPER", "WIN":
			mods |= uint32(C.srCarbonCmdMask())
		default:
			if kc, ok := darwinKeyMap[p]; ok {
				keyCode = kc
				foundKey = true
			}
		}
	}
	return mods, keyCode, foundKey
}

var darwinKeyMap = map[string]uint32{
	"A": 0x00, "S": 0x01, "D": 0x02, "F": 0x03, "H": 0x04, "G": 0x05, "Z": 0x06, "X": 0x07,
	"C": 0x08, "V": 0x09, "B": 0x0B, "Q": 0x0C, "W": 0x0D, "E": 0x0E, "R": 0x0F, "Y": 0x10,
	"T": 0x11, "1": 0x12, "2": 0x13, "3": 0x14, "4": 0x15, "6": 0x16, "5": 0x17, "9": 0x19,
	"7": 0x1A, "8": 0x1C, "0": 0x1D, "O": 0x1F, "U": 0x20, "I": 0x22, "P": 0x23, "L": 0x25,
	"J": 0x26, "K": 0x28, "N": 0x2D, "M": 0x2E,
	"F1": 0x7A, "F2": 0x78, "F3": 0x63, "F4": 0x76, "F5": 0x60, "F6": 0x61,
	"F7": 0x62, "F8": 0x64, "F9": 0x65, "F10": 0x6D, "F11": 0x67, "F12": 0x6F,
}
