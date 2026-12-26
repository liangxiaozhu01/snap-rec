package main

import (
	"bytes"
	"image"
	"image/png"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kbinani/screenshot"
)

// LongCaptureSession manages real-time vertical stitching as the user scrolls a selected region.
type LongCaptureSession struct {
	x, y, w, h int
	stopCh     chan struct{}
	stopped    atomic.Bool

	mu         sync.Mutex
	stitched   *image.RGBA
	prevFrame  *image.RGBA
	frameCount int
}

type LongCaptureStatus struct {
	Active bool `json:"active"`
	Width  int  `json:"width"`
	Height int  `json:"height"`
	Frames int  `json:"frames"`
}

func startLongCaptureSession(x, y, w, h int) (*LongCaptureSession, error) {
	first, err := screenshot.Capture(x, y, w, h)
	if err != nil {
		return nil, err
	}

	s := &LongCaptureSession{
		x:          x,
		y:          y,
		w:          w,
		h:          h,
		stopCh:     make(chan struct{}),
		stitched:   cloneRGBA(first),
		prevFrame:  first,
		frameCount: 1,
	}

	go s.loop()
	return s, nil
}

func (s *LongCaptureSession) loop() {
	ticker := time.NewTicker(110 * time.Millisecond)
	defer ticker.Stop()

	const maxHeight = 24000

	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			if s.stopped.Load() {
				return
			}
			curr, err := screenshot.Capture(s.x, s.y, s.w, s.h)
			if err != nil {
				continue
			}

			s.mu.Lock()
			if s.stitched.Bounds().Dy() >= maxHeight {
				s.mu.Unlock()
				continue
			}
			delta, seamY := findScrollDelta(s.prevFrame, curr)
			if delta >= 4 {
				s.stitched = appendStitched(s.stitched, curr, delta, seamY)
				s.prevFrame = curr
				s.frameCount++
			}
			s.mu.Unlock()
		}
	}
}

func (s *LongCaptureSession) Status() LongCaptureStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stitched == nil {
		return LongCaptureStatus{Active: !s.stopped.Load()}
	}
	return LongCaptureStatus{
		Active: !s.stopped.Load(),
		Width:  s.stitched.Bounds().Dx(),
		Height: s.stitched.Bounds().Dy(),
		Frames: s.frameCount,
	}
}

func (s *LongCaptureSession) StopAndEncodePNG() ([]byte, error) {
	if s.stopped.CompareAndSwap(false, true) {
		close(s.stopCh)
	}
	s.mu.Lock()
	img := s.stitched
	s.mu.Unlock()

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// PreviewPNG returns a fast downscaled PNG thumbnail of the current stitched image.
func (s *LongCaptureSession) PreviewPNG(maxW int) ([]byte, error) {
	s.mu.Lock()
	src := s.stitched
	s.mu.Unlock()
	if src == nil {
		return nil, nil
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, nil
	}

	dw, dh := sw, sh
	if sw > maxW && maxW > 0 {
		dw = maxW
		dh = (sh * maxW) / sw
		if dh < 1 {
			dh = 1
		}
	}

	var out *image.RGBA
	if dw == sw && dh == sh {
		out = cloneRGBA(src)
	} else {
		out = image.NewRGBA(image.Rect(0, 0, dw, dh))
		for y := 0; y < dh; y++ {
			sy := (y * sh) / dh
			srcRow := sy * src.Stride
			dstRow := y * out.Stride
			for x := 0; x < dw; x++ {
				sx := (x * sw) / dw
				sp := srcRow + sx*4
				dp := dstRow + x*4
				out.Pix[dp+0] = src.Pix[sp+0]
				out.Pix[dp+1] = src.Pix[sp+1]
				out.Pix[dp+2] = src.Pix[sp+2]
				out.Pix[dp+3] = 255
			}
		}
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *LongCaptureSession) Cancel() {
	if s.stopped.CompareAndSwap(false, true) {
		close(s.stopCh)
	}
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	copy(dst.Pix, src.Pix)
	return dst
}

// findScrollDelta estimates how many pixels the content scrolled DOWN (moved UP in the viewport)
// between prev and curr. Returns (delta, seamY) where seamY is the bottom row of the matched band in prev.
func findScrollDelta(prev, curr *image.RGBA) (int, int) {
	w := prev.Bounds().Dx()
	h := prev.Bounds().Dy()
	if w < 32 || h < 60 {
		return 0, 0
	}

	// Exclude right scrollbar (~24px) and slight left margin
	xStart := w / 16
	xEnd := w - 24
	if xEnd <= xStart+16 {
		xStart = 0
		xEnd = w
	}
	xStep := 4
	if xEnd-xStart > 800 {
		xStep = 6
	}

	// Pick a template band in the lower-middle of prev (avoids sticky top headers & bottom footers)
	bandH := h / 6
	if bandH < 24 {
		bandH = 24
	}
	if bandH > 48 {
		bandH = 48
	}
	bandTop := (h * 68) / 100
	if bandTop+bandH > h-4 {
		bandTop = h - bandH - 4
	}
	if bandTop < 8 {
		bandTop = 8
	}

	// Quick check: if frame didn't change at the template band, user hasn't scrolled
	if bandMAD(prev, bandTop, curr, bandTop, bandH, xStart, xEnd, xStep) < 2.0 {
		return 0, 0
	}

	// Search upward in curr (content moved up by delta pixels => found at bandTop - delta)
	maxDelta := bandTop - 2
	if maxDelta < 6 {
		return 0, 0
	}

	bestDelta := 0
	bestMAD := 1e9

	// Coarse search (step 2) then refine around best
	for d := 4; d <= maxDelta; d += 2 {
		mad := bandMAD(prev, bandTop, curr, bandTop-d, bandH, xStart, xEnd, xStep)
		if mad < bestMAD {
			bestMAD = mad
			bestDelta = d
		}
	}

	// Fine refine +/- 2px
	lo := bestDelta - 2
	if lo < 4 {
		lo = 4
	}
	hi := bestDelta + 2
	if hi > maxDelta {
		hi = maxDelta
	}
	for d := lo; d <= hi; d++ {
		mad := bandMAD(prev, bandTop, curr, bandTop-d, bandH, xStart, xEnd, xStep)
		if mad < bestMAD {
			bestMAD = mad
			bestDelta = d
		}
	}

	if bestMAD > 14.0 {
		return 0, 0
	}
	return bestDelta, bandTop + bandH
}

func bandMAD(a *image.RGBA, aTop int, b *image.RGBA, bTop int, bandH, xStart, xEnd, xStep int) float64 {
	var sum int64
	var count int64
	for dy := 0; dy < bandH; dy += 2 {
		aRow := (aTop + dy) * a.Stride
		bRow := (bTop + dy) * b.Stride
		for x := xStart; x < xEnd; x += xStep {
			ao := aRow + x*4
			bo := bRow + x*4
			dr := int(a.Pix[ao+0]) - int(b.Pix[bo+0])
			dg := int(a.Pix[ao+1]) - int(b.Pix[bo+1])
			db := int(a.Pix[ao+2]) - int(b.Pix[bo+2])
			if dr < 0 {
				dr = -dr
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			sum += int64(dr + dg + db)
			count += 3
		}
	}
	if count == 0 {
		return 255
	}
	return float64(sum) / float64(count)
}

// appendStitched extends stitched by delta pixels and copies the newly revealed lower portion of curr
// starting at the seam so sticky footers don't duplicate.
func appendStitched(stitched, curr *image.RGBA, delta, seamY int) *image.RGBA {
	w := stitched.Bounds().Dx()
	oldH := stitched.Bounds().Dy()
	currH := curr.Bounds().Dy()
	newH := oldH + delta

	dst := image.NewRGBA(image.Rect(0, 0, w, newH))

	// Keep existing stitched pixels up to the seam
	tailFromSeam := currH - seamY
	keepH := oldH - tailFromSeam
	if keepH < 0 {
		keepH = 0
	}
	if keepH > oldH {
		keepH = oldH
	}
	copy(dst.Pix[:keepH*dst.Stride], stitched.Pix[:keepH*stitched.Stride])

	// Copy from curr starting at (seamY - delta) down to currH
	srcStartY := seamY - delta
	if srcStartY < 0 {
		srcStartY = 0
	}
	for y := srcStartY; y < currH; y++ {
		dy := keepH + (y - srcStartY)
		if dy >= newH {
			break
		}
		copy(
			dst.Pix[dy*dst.Stride:(dy+1)*dst.Stride],
			curr.Pix[y*curr.Stride:(y+1)*curr.Stride],
		)
	}
	return dst
}
