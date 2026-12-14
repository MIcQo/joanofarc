package engine

import (
	"bytes"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"joanofarc/internal/input"
)

// TestScreenshotName: 0x603B20 pads the index to three digits ("00" below
// 10, "0" below 100) after "JOAN" and picks .JPG, or .BMP with
// output_bmp.sys.
func TestScreenshotName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		i    int
		bmp  bool
		want string
	}{{0, false, "JOAN000.JPG"}, {9, true, "JOAN009.BMP"}, {10, false, "JOAN010.JPG"}, {99, false, "JOAN099.JPG"}, {100, false, "JOAN100.JPG"}, {999, true, "JOAN999.BMP"}} {
		if got := screenshotName(c.i, c.bmp); got != c.want {
			t.Errorf("screenshotName(%d, %t) = %q, want %q", c.i, c.bmp, got, c.want)
		}
	}
}

// TestScreenshotNextFreeAndFull: the first free index is taken, the folder
// is made when missing, and with all thousand names taken nothing is written.
func TestScreenshotNextFreeAndFull(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), screenshotDir)
	p, err := writeScreenshot(dir, false, 4, 3, make([]byte, 4*3*4))
	if err != nil || filepath.Base(p) != "JOAN000.JPG" {
		t.Fatalf("first capture %q, %v", p, err)
	}
	b, _ := os.ReadFile(p)
	if _, err := jpeg.Decode(bytes.NewReader(b)); err != nil {
		t.Fatalf("not a JPEG: %v", err)
	}
	if p, err = writeScreenshot(dir, true, 2, 2, make([]byte, 16)); err != nil || filepath.Base(p) != "JOAN000.BMP" {
		t.Fatalf("bmp capture %q, %v", p, err)
	}
	if p, _ = nextScreenshotPath(dir, false); filepath.Base(p) != "JOAN001.JPG" {
		t.Fatalf("next free %q", p)
	}
	for i := 0; i < screenshotMax; i++ {
		if err := os.WriteFile(filepath.Join(dir, screenshotName(i, true)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := writeScreenshot(dir, true, 2, 2, make([]byte, 16)); err != errScreenshotFull {
		t.Fatalf("full folder: %v", err)
	}
}

// TestCaptureScreenKeyLive: the Capture Screen key (action 0x37) of the
// running mission writes ScreenShot/JOAN000.JPG from the next rendered frame
// and queues SYSDET row 1 on the SMS ticker as an interrupting line (0x52F930
// -> 0x603B20, 0x6E5700(0x4DAEF0(), 2, 0)).
func TestCaptureScreenKeyLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	eng.Config.SaveDir = t.TempDir()
	ps := eng.preview.play
	h := eng.preview.hud
	win.EnqueueInput(actionKey(t, ps, input.ActCaptureScreen))
	eng.StepFrame(33 * time.Millisecond)
	frames(eng, win, 2, 33*time.Millisecond)
	want := h.assets.String("SYSDET", sysdetCapturedRow)
	if want == "" || !strings.Contains(want, "captured") {
		t.Fatalf("SYSDET 1 = %q", want)
	}
	found := false
	for _, n := range h.sms.Nodes {
		if n.Text == want && n.Kind == smsKindInterrupt && n.Flag == 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("SYSDET 1 not on the ticker: %+v", h.sms.Nodes)
	}
	if ps.shot.pending {
		t.Fatal("capture still pending after a rendered frame")
	}
	if _, err := os.Stat(filepath.Join(eng.Config.SaveDir, screenshotDir, "JOAN000.JPG")); err != nil {
		t.Fatalf("no screenshot written: %v", err)
	}
}

// TestEncodeScreenshotAlphaZero: a GL readback with alpha 0 must still encode
// its colour, not premultiplied black.
func TestEncodeScreenshotAlphaZero(t *testing.T) {
	const w, h = 8, 8
	rgba := make([]byte, w*h*4)
	for i := 0; i < len(rgba); i += 4 {
		rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = 200, 200, 200, 0
	}
	data, err := encodeScreenshot(w, h, rgba, false)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := img.At(4, 4).RGBA()
	if r>>8 < 150 {
		t.Errorf("alpha-0 pixel encoded dark: r=%d", r>>8)
	}
	if rgba[3] != 0 {
		t.Error("encode mutated the caller's buffer")
	}
}
