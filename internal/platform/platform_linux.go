//go:build linux

package platform

import (
	"fmt"
	"image"
	"os/exec"
)

type linuxHost struct{}

func StartHost(cb Callbacks) Host { return &linuxHost{} }

func (h *linuxHost) UpdateHotkeys(snapKey, recordKey string) {}
func (h *linuxHost) ShowRecordBorder(x, y, w, hgt int)       {}
func (h *linuxHost) HideRecordBorder()                                           {}
func (h *linuxHost) SetOverlayWindowMode(frameless bool, excludeFromCapture bool) {}
func (h *linuxHost) SetOverlayWindowBounds(x, y, w, hgt int) bool                 { return false }
func (h *linuxHost) SetLongCaptureClickGuard(enabled bool)                        {}
func (h *linuxHost) GetWorkArea() (int, int, int, int, bool)                      { return 0, 0, 0, 0, false }
func (h *linuxHost) GetPrimaryScale() float64                                     { return 1.0 }
func (h *linuxHost) ForceForeground()                                             {}
func (h *linuxHost) Stop()                                                        {}

func SetAutoStart(enabled bool) error {
	// Reserved for future Linux ~/.config/autostart/*.desktop implementation
	return nil
}

func CopyPNGToClipboard(pngData []byte) error {
	return fmt.Errorf("linux native clipboard not yet implemented; falling back to web clipboard")
}

func OpenFolder(dir string) error {
	return exec.Command("xdg-open", dir).Start()
}

func DrawCursorOnImage(img *image.RGBA, originX, originY int) {}

func GetVisibleWindows(ox, oy, ow, oh int) []WindowRect { return nil }
