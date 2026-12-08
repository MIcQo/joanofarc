// Package image implements byte-exact texture decoders for the image formats
// shipped with Joan of Arc: DDS (DXT1/3/5 + uncompressed + cube maps), TGA
// (raw and RLE), BMP (8-bit paletted, 24-bit, 32-bit, plus 24-bit BGR writer
// for save previews), and PNG/JPEG via the standard library
// (docs/04-file-formats.md §8, docs/07-go-architecture.md §6).
package image

import (
	"bytes"
	"fmt"
	stdimg "image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

// PixelFormat describes the pixel storage of a decoded Texture.
type PixelFormat int

const (
	// FormatRGBA8 stores 4 bytes per pixel in R, G, B, A order, top-left origin.
	FormatRGBA8 PixelFormat = iota
	// FormatDXT1 stores BC1 / S3TC DXT1 compressed 4x4 blocks (8 bytes/block).
	FormatDXT1
	// FormatDXT3 stores BC2 / S3TC DXT3 compressed 4x4 blocks (16 bytes/block).
	FormatDXT3
	// FormatDXT5 stores BC3 / S3TC DXT5 compressed 4x4 blocks (16 bytes/block).
	FormatDXT5
)

// String returns the canonical format name.
func (f PixelFormat) String() string {
	switch f {
	case FormatRGBA8:
		return "RGBA8"
	case FormatDXT1:
		return "DXT1"
	case FormatDXT3:
		return "DXT3"
	case FormatDXT5:
		return "DXT5"
	default:
		return fmt.Sprintf("PixelFormat(%d)", int(f))
	}
}

// IsCompressed reports whether f is a GPU block-compressed S3TC format.
func (f PixelFormat) IsCompressed() bool {
	return f == FormatDXT1 || f == FormatDXT3 || f == FormatDXT5
}

// MipLevel holds one mipmap level of a texture or cube-map face.
type MipLevel struct {
	Width  int
	Height int
	Data   []byte
}

// Texture is a decoded 2D texture or cube map ready for GPU upload or CPU use.
// For 2D textures, Mips holds mip levels [0..N-1] (level 0 is full resolution).
// For cube maps (CubeMap == true), Faces holds up to 6 faces in DDS order
// (+X, -X, +Y, -Y, +Z, -Z) and Mips aliases Faces[0].
type Texture struct {
	Width        int
	Height       int
	Format       PixelFormat
	CubeMap      bool
	Mips         []MipLevel
	Faces        [6][]MipLevel
	SourceFormat string // "dds", "tga", "bmp", "png", "jpeg"
}

// FormatError reports a structural or bounds violation while decoding an image.
type FormatError struct {
	Format     string
	Offset     int64
	DocSection string
	Msg        string
}

func (e *FormatError) Error() string {
	return fmt.Sprintf("image/%s (%s) at offset %d: %s", e.Format, e.DocSection, e.Offset, e.Msg)
}

func formatErr(format string, offset int64, msg string, args ...any) error {
	return &FormatError{
		Format:     format,
		Offset:     offset,
		DocSection: "doc 04 §8",
		Msg:        fmt.Sprintf(msg, args...),
	}
}

// maxTextureDim guards against malformed headers causing unbounded allocations
// during fuzzing (doc 09 §3.1).
const maxTextureDim = 16384

// Decode auto-detects DDS, BMP, PNG, JPEG, or TGA from b's header and decodes it.
func Decode(b []byte) (*Texture, error) {
	if len(b) >= 4 && bytes.Equal(b[:4], []byte("DDS ")) {
		return DecodeDDS(b)
	}
	if len(b) >= 2 && b[0] == 'B' && b[1] == 'M' {
		return DecodeBMP(b)
	}
	if len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}) {
		return decodeStd(b, "png")
	}
	if len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF {
		return decodeStd(b, "jpeg")
	}
	return DecodeTGA(b)
}

// DecodeByExt decodes b using the file extension hint (e.g. ".dds", ".tga",
// ".bmp", ".png", ".jpg"), falling back to magic-byte detection if unknown.
func DecodeByExt(b []byte, ext string) (*Texture, error) {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "dds":
		return DecodeDDS(b)
	case "tga":
		return DecodeTGA(b)
	case "bmp":
		return DecodeBMP(b)
	case "png":
		return decodeStd(b, "png")
	case "jpg", "jpeg":
		return decodeStd(b, "jpeg")
	default:
		return Decode(b)
	}
}

func decodeStd(b []byte, kind string) (*Texture, error) {
	img, _, err := stdimg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, formatErr(kind, 0, "decode: %v", err)
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || w > maxTextureDim || h > maxTextureDim {
		return nil, formatErr(kind, 0, "invalid dimensions %dx%d", w, h)
	}
	nrgba := stdimg.NewNRGBA(stdimg.Rect(0, 0, w, h))
	draw.Draw(nrgba, nrgba.Bounds(), img, bounds.Min, draw.Src)
	return &Texture{
		Width:        w,
		Height:       h,
		Format:       FormatRGBA8,
		Mips:         []MipLevel{{Width: w, Height: h, Data: nrgba.Pix}},
		SourceFormat: kind,
	}, nil
}

// RGBA returns the level-0 image as an *image.RGBA. For DXT1/3/5 textures it
// decompresses the S3TC blocks on the CPU (useful for inspection and tests).
func (t *Texture) RGBA() (*stdimg.RGBA, error) {
	if len(t.Mips) == 0 {
		return nil, formatErr(t.SourceFormat, 0, "texture has no mip levels")
	}
	m := t.Mips[0]
	var pix []byte
	switch t.Format {
	case FormatRGBA8:
		if len(m.Data) < m.Width*m.Height*4 {
			return nil, formatErr(t.SourceFormat, 0, "short RGBA8 buffer")
		}
		pix = make([]byte, m.Width*m.Height*4)
		copy(pix, m.Data[:m.Width*m.Height*4])
	case FormatDXT1:
		pix = decompressDXT(m.Width, m.Height, m.Data, FormatDXT1)
	case FormatDXT3:
		pix = decompressDXT(m.Width, m.Height, m.Data, FormatDXT3)
	case FormatDXT5:
		pix = decompressDXT(m.Width, m.Height, m.Data, FormatDXT5)
	default:
		return nil, formatErr(t.SourceFormat, 0, "unsupported pixel format %v", t.Format)
	}
	return &stdimg.RGBA{
		Pix:    pix,
		Stride: m.Width * 4,
		Rect:   stdimg.Rect(0, 0, m.Width, m.Height),
	}, nil
}
