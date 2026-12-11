package image

import (
	"bytes"
	"encoding/binary"
	stdimg "image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDDSCompressedAndUncompressed(t *testing.T) {
	// 1. DXT1 4x4 single block: solid red (RGB565 0xF800) on all 16 pixels.
	var dxt1Block [8]byte
	binary.LittleEndian.PutUint16(dxt1Block[0:2], 0xF800)
	binary.LittleEndian.PutUint16(dxt1Block[2:4], 0x0000)
	// All index bits 0 -> every pixel picks c0 (red).
	dxt1Bytes, err := MarshalDDS(&Texture{
		Width:  4,
		Height: 4,
		Format: FormatDXT1,
		Mips:   []MipLevel{{Width: 4, Height: 4, Data: dxt1Block[:]}},
	})
	if err != nil {
		t.Fatalf("MarshalDDS DXT1: %v", err)
	}
	got, err := Decode(dxt1Bytes)
	if err != nil {
		t.Fatalf("Decode DXT1: %v", err)
	}
	if got.Format != FormatDXT1 || got.Width != 4 || got.Height != 4 || len(got.Mips) != 1 {
		t.Fatalf("unexpected DXT1 header: %+v", got)
	}
	rgba, err := got.RGBA()
	if err != nil {
		t.Fatalf("DXT1 RGBA: %v", err)
	}
	if c := rgba.RGBAAt(2, 2); c != (color.RGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("DXT1 decompressed pixel = %+v, want red", c)
	}

	// 2. DXT5 4x4 block with alpha = 128 on all pixels.
	var dxt5Block [16]byte
	dxt5Block[0] = 128                                     // a0
	dxt5Block[1] = 64                                      // a1 -> index 0 selects a0 (128)
	binary.LittleEndian.PutUint16(dxt5Block[8:10], 0x07E0) // pure green
	dxt5Bytes, err := MarshalDDS(&Texture{
		Width:  4,
		Height: 4,
		Format: FormatDXT5,
		Mips:   []MipLevel{{Width: 4, Height: 4, Data: dxt5Block[:]}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got5, err := DecodeDDS(dxt5Bytes)
	if err != nil {
		t.Fatalf("DecodeDDS DXT5: %v", err)
	}
	rgba5, err := got5.RGBA()
	if err != nil {
		t.Fatal(err)
	}
	if c := rgba5.RGBAAt(0, 0); c != (color.RGBA{R: 0, G: 255, B: 0, A: 128}) {
		t.Fatalf("DXT5 decompressed pixel = %+v, want green alpha 128", c)
	}

	// 3. Uncompressed A4R4G4B4 (48 shipped DDS files use this format, doc 04 §8).
	a4 := make([]byte, ddsTotalHeaderSize+2*2*2)
	copy(a4[:4], "DDS ")
	hdr := a4[4:ddsTotalHeaderSize]
	binary.LittleEndian.PutUint32(hdr[0:4], ddsHeaderSize)
	binary.LittleEndian.PutUint32(hdr[8:12], 2)  // height
	binary.LittleEndian.PutUint32(hdr[12:16], 2) // width
	pf := hdr[72 : 72+ddsPixelFormatSize]
	binary.LittleEndian.PutUint32(pf[0:4], ddsPixelFormatSize)
	binary.LittleEndian.PutUint32(pf[4:8], ddpfRGB|ddpfAlphaPixels)
	binary.LittleEndian.PutUint32(pf[12:16], 16)
	binary.LittleEndian.PutUint32(pf[16:20], 0x0F00)
	binary.LittleEndian.PutUint32(pf[20:24], 0x00F0)
	binary.LittleEndian.PutUint32(pf[24:28], 0x000F)
	binary.LittleEndian.PutUint32(pf[28:32], 0xF000)
	// Pixel (0,0): A=0xF, R=0xF, G=0x0, B=0xF -> (255, 0, 255, 255)
	binary.LittleEndian.PutUint16(a4[ddsTotalHeaderSize:], 0xFF0F)
	gotA4, err := DecodeDDS(a4)
	if err != nil {
		t.Fatalf("DecodeDDS A4R4G4B4: %v", err)
	}
	if gotA4.Format != FormatRGBA8 {
		t.Fatalf("A4R4G4B4 format = %v, want RGBA8", gotA4.Format)
	}
	p0 := gotA4.Mips[0].Data[:4]
	if p0[0] != 255 || p0[1] != 0 || p0[2] != 255 || p0[3] != 255 {
		t.Fatalf("A4R4G4B4 pixel 0 = %v, want [255 0 255 255]", p0)
	}
}

func TestTGARawAndRLE(t *testing.T) {
	// 2x2 image: top-left red, top-right green, bottom-left blue, bottom-right white.
	rgba := []byte{
		255, 0, 0, 255, 0, 255, 0, 128,
		0, 0, 255, 255, 255, 255, 255, 255,
	}
	rawTGA, err := MarshalTGA32(2, 2, rgba)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(rawTGA)
	if err != nil {
		t.Fatalf("Decode TGA raw: %v", err)
	}
	if !bytes.Equal(got.Mips[0].Data, rgba) {
		t.Fatalf("TGA raw mismatch:\n got=%v\nwant=%v", got.Mips[0].Data, rgba)
	}

	// Synthetic Type 10 (RLE) 2x2 top-down 32-bit TGA: run of 4 BGRA pixels (10,20,30,40).
	rle := make([]byte, tgaHeaderSize+1+4)
	rle[2] = 10
	binary.LittleEndian.PutUint16(rle[12:14], 2)
	binary.LittleEndian.PutUint16(rle[14:16], 2)
	rle[16] = 32
	rle[17] = 0x28 // top-left origin
	rle[tgaHeaderSize] = 0x80 | 3
	copy(rle[tgaHeaderSize+1:], []byte{30, 20, 10, 40}) // BGRA -> RGBA(10,20,30,40)
	gotRLE, err := DecodeTGA(rle)
	if err != nil {
		t.Fatalf("DecodeTGA RLE: %v", err)
	}
	for i := 0; i < 4; i++ {
		px := gotRLE.Mips[0].Data[i*4 : i*4+4]
		if !bytes.Equal(px, []byte{10, 20, 30, 40}) {
			t.Fatalf("RLE pixel %d = %v, want [10 20 30 40]", i, px)
		}
	}
}

func TestBMP24And8BitPaletted(t *testing.T) {
	// 3x2 image (non-multiple-of-4 width tests 4-byte row stride padding!).
	rgba := []byte{
		10, 20, 30, 255, 40, 50, 60, 255, 70, 80, 90, 255,
		100, 110, 120, 255, 130, 140, 150, 255, 160, 170, 180, 255,
	}
	bmpBytes, err := MarshalBMP24(3, 2, rgba)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(bmpBytes)
	if err != nil {
		t.Fatalf("Decode BMP24: %v", err)
	}
	if !bytes.Equal(got.Mips[0].Data, rgba) {
		t.Fatalf("BMP24 round-trip mismatch")
	}

	// Verify 512x256 save preview BMP exact byte size (393,270 bytes; doc 04 §8).
	preview, err := MarshalBMP24(512, 256, make([]byte, 512*256*4))
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) != 393270 {
		t.Fatalf("512x256 BMP size = %d, want 393270", len(preview))
	}

	// 8-bit paletted greyscale BMP (2x1, row padded to 4 bytes).
	const hdrSz = bmpFileHeaderSize + bmpInfoHeaderMin
	palOff := hdrSz
	pixOff := hdrSz + 256*4
	b8 := make([]byte, pixOff+4)
	b8[0], b8[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(b8[2:6], uint32(len(b8)))
	binary.LittleEndian.PutUint32(b8[10:14], uint32(pixOff))
	binary.LittleEndian.PutUint32(b8[14:18], bmpInfoHeaderMin)
	binary.LittleEndian.PutUint32(b8[18:22], 2)
	binary.LittleEndian.PutUint32(b8[22:26], 1)
	binary.LittleEndian.PutUint16(b8[26:28], 1)
	binary.LittleEndian.PutUint16(b8[28:30], 8)
	for i := 0; i < 256; i++ {
		p := palOff + i*4
		b8[p], b8[p+1], b8[p+2] = byte(i), byte(i), byte(i)
	}
	b8[pixOff] = 42
	b8[pixOff+1] = 200
	got8, err := DecodeBMP(b8)
	if err != nil {
		t.Fatalf("DecodeBMP 8-bit: %v", err)
	}
	if got8.Mips[0].Data[0] != 42 || got8.Mips[0].Data[4] != 200 {
		t.Fatalf("8-bit BMP pixels = %v", got8.Mips[0].Data)
	}
}

func TestPNGAndJPEGStdlib(t *testing.T) {
	img := stdimg.NewNRGBA(stdimg.Rect(0, 0, 4, 4))
	img.SetNRGBA(1, 2, color.NRGBA{R: 12, G: 34, B: 56, A: 200})

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	gotPNG, err := Decode(pngBuf.Bytes())
	if err != nil || gotPNG.SourceFormat != "png" || gotPNG.Width != 4 || gotPNG.Height != 4 {
		t.Fatalf("Decode PNG failed: tex=%+v err=%v", gotPNG, err)
	}
	pIdx := (2*4 + 1) * 4
	if !bytes.Equal(gotPNG.Mips[0].Data[pIdx:pIdx+4], []byte{12, 34, 56, 200}) {
		t.Fatalf("PNG pixel mismatch: %v", gotPNG.Mips[0].Data[pIdx:pIdx+4])
	}

	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, nil); err != nil {
		t.Fatal(err)
	}
	gotJPG, err := Decode(jpgBuf.Bytes())
	if err != nil || gotJPG.SourceFormat != "jpeg" || gotJPG.Width != 4 || gotJPG.Height != 4 {
		t.Fatalf("Decode JPEG failed: tex=%+v err=%v", gotJPG, err)
	}
}

func FuzzDecode(f *testing.F) {
	if b, err := MarshalBMP24(2, 2, make([]byte, 16)); err == nil {
		f.Add(b)
	}
	if b, err := MarshalTGA32(2, 2, make([]byte, 16)); err == nil {
		f.Add(b)
	}
	if b, err := MarshalDDS(&Texture{Width: 4, Height: 4, Format: FormatDXT1, Mips: []MipLevel{{Width: 4, Height: 4, Data: make([]byte, 8)}}}); err == nil {
		f.Add(b)
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Decode(data)
		_, _ = DecodeDDS(data)
		_, _ = DecodeTGA(data)
		_, _ = DecodeBMP(data)
	})
}

// TestAllShippedImages is a T1 invariant test verifying every DDS/TGA/BMP in
// JOA_DATA_DIR decodes cleanly (doc 04 §8). Skips when JOA_DATA_DIR is unset.
func TestAllShippedImages(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 image test")
	}
	counts := map[string]int{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if p != root && (n == "src" || n == "re") && filepath.Dir(p) == root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), "._") {
			return nil // macOS AppleDouble
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".dds" && ext != ".tga" && ext != ".bmp" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Errorf("read %s: %v", p, err)
			return nil
		}
		if _, err := DecodeByExt(b, ext); err != nil {
			t.Errorf("decode %s: %v", p, err)
			return nil
		}
		counts[ext]++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("decoded images: %v", counts)
}
