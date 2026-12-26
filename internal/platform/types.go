package platform

import (
	_ "embed"
	"image"
)

//go:embed assets/trayicon.png
var TrayIconPNG []byte

// Callbacks bridges native OS events (tray menu clicks, global hotkeys) back to the app.
type Callbacks struct {
	OnAction      func(action string) // "screenshot" | "record" | "settings" | "home"
	OnQuit        func()
	GetLanguage   func() string
	InitialSnapHK string
	InitialRecHK  string
}

// WindowRect describes a visible top-level window in screen pixel coordinates (top-to-bottom Z-order).
type WindowRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Host represents the OS-specific native integration (tray, hotkeys, recording border).
type Host interface {
	UpdateHotkeys(snapKey, recordKey string)
	ShowRecordBorder(x, y, w, h int)
	HideRecordBorder()
	SetOverlayWindowMode(frameless bool, excludeFromCapture bool)
	SetOverlayWindowBounds(x, y, w, h int) bool
	SetLongCaptureClickGuard(enabled bool)
	GetWorkArea() (x, y, w, h int, ok bool)
	GetPrimaryScale() float64
	ForceForeground()
	Stop()
}

// Classic crisp 14x21 arrow cursor bitmap:
// '.' = transparent, 'W' = white border, 'B' = dark fill
var cursorSprite = []string{
	"W.............",
	"WW............",
	"WBW...........",
	"WBBW..........",
	"WBBBW.........",
	"WBBBBW........",
	"WBBBBBW.......",
	"WBBBBBBW......",
	"WBBBBBBBW.....",
	"WBBBBBBBBW....",
	"WBBBBBBBBBW...",
	"WBBBBBBBBBBW..",
	"WBBBBBBWWWWWW.",
	"WBBBWBBW......",
	"WBBW.WBBW.....",
	"WBW..WBBW.....",
	"WW....WBBW....",
	"W.....WBBW....",
	".......WBBW...",
	".......WW.....",
}

// DrawPointerSprite renders a crisp arrow pointer onto img at local coordinates (lx, ly).
func DrawPointerSprite(img *image.RGBA, lx, ly int) {
	if img == nil {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if lx < -14 || ly < -20 || lx >= w || ly >= h {
		return
	}
	for rowIdx, row := range cursorSprite {
		py := ly + rowIdx
		if py < 0 || py >= h {
			continue
		}
		for colIdx := 0; colIdx < len(row); colIdx++ {
			ch := row[colIdx]
			if ch == '.' {
				continue
			}
			px := lx + colIdx
			if px < 0 || px >= w {
				continue
			}
			off := py*img.Stride + px*4
			if ch == 'W' {
				img.Pix[off+0] = 255
				img.Pix[off+1] = 255
				img.Pix[off+2] = 255
				img.Pix[off+3] = 255
			} else {
				img.Pix[off+0] = 17
				img.Pix[off+1] = 24
				img.Pix[off+2] = 39
				img.Pix[off+3] = 255
			}
		}
	}
}
