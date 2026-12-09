package resources

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func TestParseStringTable(t *testing.T) {
	src := "2\r\n2\r\nBUY|1\r\nMAINGAME|2\r\n#\r\n1|BUY|1|The Seller's Inventory\r\n284|MAINGAME|5| (Time left: %1d %1p{minute|minutes})\r\n285|MAINGAME|6|caf\xe9\r\n"
	tb, err := ParseStringTable([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := tb.Get("buy", 1); s != "The Seller's Inventory" {
		t.Fatalf("got %q", s)
	}
	if s, _ := tb.Get("MAINGAME", 5); s != " (Time left: %1d %1p{minute|minutes})" {
		t.Fatalf("pipe in text lost: %q", s)
	}
	if s, _ := tb.Get("MAINGAME", 6); s != "café" {
		t.Fatalf("windows-1252 not decoded: %q", s)
	}
	if s, ok := tb.ByID(1); !ok || s == "" {
		t.Fatal("ByID")
	}
	if _, err := ParseStringTable([]byte("1\r\n1\r\nA|1\r\n#\r\nbroken\r\n")); err == nil {
		t.Fatal("malformed row accepted")
	}
}

func TestMeasureGridFont(t *testing.T) {
	// 2 cells of 4x4 with margin 1: glyph 'A' = 2x2 box at (1,2) in cell, 'B' empty.
	img := image.NewNRGBA(image.Rect(0, 0, 12, 6))
	img.SetNRGBA(1+1, 1+2, color.NRGBA{A: 255})
	img.SetNRGBA(1+2, 1+3, color.NRGBA{A: 255})
	f := MeasureGridFont(img, GridFontSpec{Name: "t", CellW: 4, CellH: 4, PerRow: 2, First: 'A', Last: 'B', Margin: 1, Spacing: 1})
	a := f.Glyphs[0]
	if a.X1 != 2 || a.Y1 != 3 || a.X2 != 3 || a.Y2 != 4 || a.Width != 2 || a.Height != 2 || a.YOffset != 2-2 {
		t.Fatalf("A = %+v", a)
	}
	b := f.Glyphs[1]
	if b.Width != 1 || b.Height != 1 {
		t.Fatalf("empty cell should collapse to 1x1 like 0x628490, got %+v", b)
	}
	if f.M1 != 2 {
		t.Fatalf("M1 = %d", f.M1)
	}
}

func openInstall(t *testing.T) *UIAssets {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := OpenUIAssets(fsys, QualityHigh)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestShippedUIAssets(t *testing.T) {
	a := openInstall(t)
	if a.Strings == nil || a.Strings.Count() != 367 {
		t.Fatalf("t_interf.txr strings = %v", a.Strings)
	}
	for sec, n := range a.Strings.Sections {
		for i := 1; i <= n; i++ {
			if _, ok := a.Strings.Get(sec, i); !ok {
				t.Errorf("section %s missing index %d", sec, i)
			}
		}
	}
	if s := a.String("MAINGAME", 1); s != "COMPLETED!" {
		t.Errorf("MAINGAME 1 = %q", s)
	}
	row, ok := a.Sprite("MAINGAME", "PHPBAR")
	if !ok || row.Width <= 0 || row.Texture == "" {
		t.Fatalf("PHPBAR = %+v %v", row, ok)
	}
	img, err := a.Atlas(row.Texture)
	if err != nil {
		t.Fatalf("atlas %q: %v", row.Texture, err)
	}
	if row.SrcX2 >= img.Rect.Dx() || row.SrcY2 >= img.Rect.Dy() {
		t.Errorf("PHPBAR source %+v outside atlas %v", row, img.Rect)
	}
	f, err := a.Font("Goudy_12")
	if err != nil || f.Grid || f.M3 != 4 {
		t.Fatalf("Goudy_12: %+v %v", f, err)
	}
	if _, err := a.Atlas(f.Atlas); err != nil {
		t.Fatalf("font atlas: %v", err)
	}
	for _, spec := range GridFonts {
		gf, err := a.Font(spec.Name)
		if err != nil {
			t.Errorf("grid font %q: %v", spec.Name, err)
			continue
		}
		if gf.M1 < 4 || gf.M1 > spec.CellH {
			t.Errorf("grid font %q: line height %d outside 4..%d (alpha scan wrong?)", spec.Name, gf.M1, spec.CellH)
		}
	}
	for _, n := range ProportionalFonts {
		if _, err := a.Font(n); err != nil {
			t.Errorf("font %q: %v", n, err)
		}
	}
	if !strings.EqualFold(a.String("OPTMENU", 3), "Music Volume") {
		t.Errorf("OPTMENU 3 = %q", a.String("OPTMENU", 3))
	}
}
