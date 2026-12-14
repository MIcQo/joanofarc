package engine

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
)

// In-game screen capture (action 0x37, DEFAULTK row 55 "Capture Screen",
// default F10) [C: dq 0x52F930 l.43-56, dq 0x603B20, dq 0x5A9040, dq
// 0x4DAEF0]. The in-game key handler 0x52F930, with the game state
// *(0xA51294) > 9 (0x41C7E0), tests the key edge 0x4CB820(scheme, 0x37)
// (scheme DAT_00A5B9F8, or DAT_00A5B9FC while it is 4), writes the
// screenshot 0x603B20 and then queues SYSDET row 1 ("The current screen has
// been captured to file.") on the SMS ticker as 0x6E5700(text, 2, 0): kind
// 2 interrupts the shown line, flag 0. The notice is posted whether or not
// the file could be written.
//
// 0x603B20 makes "ScreenShot\" when it is missing (0x590C00 / 0x7B349B), then
// takes the first free name "ScreenShot\JOAN" + index (zero padded to three
// digits: "00" below 10, "0" below 100) + extension for index 0..999; with
// all thousand taken nothing is written. The extension is ".JPG" (libjpeg
// 0x5A9040, jpeg_set_quality(80, TRUE) at 0x5A910F) unless output_bmp.sys
// exists, then ".BMP" (0x611E70). The pixels are the front buffer
// (IDirect3DDevice8::GetFrontBuffer, vtable +0x78) at the viewport size
// DAT_00A4885C x DAT_00A48860.
//
// [PORT] The capture folder is <SaveDir>/ScreenShot (the install folder is
// read-only in the port), and the pixels are the window framebuffer of the
// next rendered frame (GL keeps no front buffer to read back after a swap).
// The key is sampled in the world tick, so a capture is not taken while the
// world is paused or a page owns the input.

const (
	screenshotDir     = "ScreenShot"
	screenshotPrefix  = "JOAN"
	screenshotMax     = 1000
	screenshotJPEGQ   = 80 // 0x5A910F: push 0x50 -> jpeg_set_quality
	sysdetCapturedRow = 1  // SYSDET row 1 (0x4DAEF0)
	smsKindInterrupt  = 2  // 0x6E5700 kind 2
)

// errScreenshotFull is returned when JOAN000..JOAN999 all exist.
var errScreenshotFull = errors.New("engine: screenshot names JOAN000..JOAN999 all taken")

// screenCapture is the pending in-game capture of a play session.
type screenCapture struct {
	pending bool
	// cfg returns the capture folder ("" = no writable folder) and the
	// output_bmp.sys flag; set by the session builder from the engine config.
	cfg func() (dir string, bmp bool)
}

// screenshotName is the file name of index i (0..999).
func screenshotName(i int, bmp bool) string {
	pad := ""
	switch {
	case i < 10:
		pad = "00"
	case i < 100:
		pad = "0"
	}
	ext := ".JPG"
	if bmp {
		ext = ".BMP"
	}
	return screenshotPrefix + pad + strconv.Itoa(i) + ext
}

// nextScreenshotPath makes dir when missing and returns the first free name.
func nextScreenshotPath(dir string, bmp bool) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for i := 0; i < screenshotMax; i++ {
		p := filepath.Join(dir, screenshotName(i, bmp))
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			return p, nil
		}
	}
	return "", errScreenshotFull
}

// encodeScreenshot encodes top-down RGBA8 pixels as JPEG quality 80 or as a
// 24-bit BMP.
func encodeScreenshot(w, h int, rgba []byte, bmp bool) ([]byte, error) {
	if bmp {
		return resources.MarshalBMP24(w, h, rgba)
	}
	if w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		return nil, errors.New("engine: screenshot pixel buffer too small")
	}
	// The default framebuffer may read back alpha 0; JPEG has no alpha, so
	// force the copy opaque before the encoder premultiplies it to black.
	pix := make([]byte, w*h*4)
	copy(pix, rgba)
	for i := 3; i < len(pix); i += 4 {
		pix[i] = 0xFF
	}
	img := &image.RGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: screenshotJPEGQ}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// writeScreenshot stores one capture under dir and returns its path.
func writeScreenshot(dir string, bmp bool, w, h int, rgba []byte) (string, error) {
	p, err := nextScreenshotPath(dir, bmp)
	if err != nil {
		return "", err
	}
	data, err := encodeScreenshot(w, h, rgba, bmp)
	if err != nil {
		return "", err
	}
	return p, os.WriteFile(p, data, 0o644)
}

// captureScreenKey is the action 0x37 branch of 0x52F930: the capture is
// queued for the next rendered frame and SYSDET row 1 goes to the SMS
// ticker (kind 2, flag 0).
func (ps *playSession) captureScreenKey() {
	ps.shot.pending = true
	if sc := ps.scriptHost(); sc != nil {
		ws := sc.State()
		ws.Notices = append(ws.Notices, gscript.SMSNotice{Table: "SYSDET", Row: sysdetCapturedRow, Kind: smsKindInterrupt})
	}
}

// flushScreenshot writes a queued capture from the frame just rendered.
// read returns the framebuffer size and its top-down RGBA8 pixels.
func (ps *playSession) flushScreenshot(read func() (int, int, []byte)) (string, error) {
	if ps == nil || !ps.shot.pending {
		return "", nil
	}
	ps.shot.pending = false
	if ps.shot.cfg == nil || read == nil {
		return "", nil
	}
	dir, bmp := ps.shot.cfg()
	if dir == "" {
		return "", nil
	}
	w, h, rgba := read()
	return writeScreenshot(dir, bmp, w, h, rgba)
}
