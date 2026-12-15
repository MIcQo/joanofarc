package engine

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"joanofarc/internal/savecompat"
)

// fakeSaveHost returns fixed save bytes and, when bmp is set, a preview.
type fakeSaveHost struct {
	data   []byte
	bmp    []byte
	loaded int
}

func (h *fakeSaveHost) SaveBytes(time.Time, string, bool) ([]byte, error) { return h.data, nil }
func (h *fakeSaveHost) Load(*savecompat.SAVFile) (loadReport, error) {
	h.loaded++
	return loadReport{}, nil
}
func (h *fakeSaveHost) SavePreview() ([]byte, bool, error) { return h.bmp, h.bmp != nil, nil }

func retailSaveBytes(t *testing.T) []byte {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	b, err := os.ReadFile(filepath.Join(root, "SAVE", "Mission1-AutoSave.SAV"))
	if err != nil {
		t.Skip(err)
	}
	return b
}

// TestSavePreviewBMPNextToSave: every save write is followed by the preview
// picture <save name without extension>.BMP (0x4731E0 / 0x473550); a host
// without a preview (no_save_preview_pict.sys) writes none.
func TestSavePreviewBMPNextToSave(t *testing.T) {
	dir := t.TempDir()
	h := &fakeSaveHost{data: []byte("sav"), bmp: []byte("BMpicture")}
	b := newSaveDirBackend(dir, nil)
	b.host = h
	if err := b.AutoSave(1); err != nil {
		t.Fatal(err)
	}
	name := savecompat.AutoSaveFileName("", 1)
	bmpName := name[:len(name)-len(filepath.Ext(name))] + ".BMP"
	got, err := os.ReadFile(filepath.Join(dir, bmpName))
	if err != nil || !bytes.Equal(got, h.bmp) {
		t.Fatalf("preview %s: %q %v", bmpName, got, err)
	}
	dir2 := t.TempDir()
	b2 := newSaveDirBackend(dir2, nil)
	b2.host = &fakeSaveHost{data: []byte("sav")}
	if err := b2.AutoSave(1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir2, bmpName)); err == nil {
		t.Fatal("no preview host: no .BMP expected")
	}
}

// TestSaveFlag80Rejected: a save whose header flags byte has bit 0x80 is
// refused by the runtime load paths (0x477D80); a clean one loads.
func TestSaveFlag80Rejected(t *testing.T) {
	raw := retailSaveBytes(t)
	if _, err := parseLoadableSAV(raw, nil); err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(raw, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sf.Header.Flags |= 0x80
	bad, err := savecompat.MarshalSAV(sf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseLoadableSAV(bad, nil); !errors.Is(err, errSaveRejected) {
		t.Fatalf("flag 0x80: %v, want errSaveRejected", err)
	}
	dir := t.TempDir()
	h := &fakeSaveHost{data: bad}
	b := newSaveDirBackend(dir, nil)
	b.host = h
	if err := b.AutoSave(1); err != nil {
		t.Fatal(err)
	}
	if len(b.Slots()) != 0 {
		t.Fatalf("flagged save listed: %d slots (0x4770A0 drops it)", len(b.Slots()))
	}
	// The load path refuses it too (a file listed before it was flagged).
	b.files = []string{savecompat.AutoSaveFileName("", 1)}
	if err := b.Load(0); !errors.Is(err, errSaveRejected) || h.loaded != 0 {
		t.Fatalf("backend load: %v (host loads %d)", err, h.loaded)
	}
	h.data = raw
	if err := b.AutoSave(1); err != nil {
		t.Fatal(err)
	}
	if len(b.Slots()) != 1 {
		t.Fatalf("clean save not listed: %d slots", len(b.Slots()))
	}
	if err := b.Load(0); err != nil || h.loaded != 1 {
		t.Fatalf("clean load: %v (host loads %d)", err, h.loaded)
	}
}
