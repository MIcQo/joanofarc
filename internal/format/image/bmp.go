package image

import "encoding/binary"

const (
	bmpFileHeaderSize = 14
	bmpInfoHeaderMin  = 40
)

// DecodeBMP parses uncompressed Windows BMP files covering every shipped variant
// (doc 04 §8: 8-bit paletted greyscale/color, 24-bit BGR, 32-bit BGRA, both
// bottom-up and top-down row orders). Returned RGBA8 data has top-left origin.
func DecodeBMP(b []byte) (*Texture, error) {
	if len(b) < bmpFileHeaderSize+bmpInfoHeaderMin {
		return nil, formatErr("bmp", 0, "short file: %d bytes", len(b))
	}
	if b[0] != 'B' || b[1] != 'M' {
		return nil, formatErr("bmp", 0, "bad magic %q, want \"BM\"", string(b[:2]))
	}
	pixelOff := int(binary.LittleEndian.Uint32(b[10:14]))
	dibSize := int(binary.LittleEndian.Uint32(b[14:18]))
	if dibSize < bmpInfoHeaderMin || bmpFileHeaderSize+dibSize > len(b) {
		return nil, formatErr("bmp", 14, "invalid DIB header size %d", dibSize)
	}

	width := int(int32(binary.LittleEndian.Uint32(b[18:22])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(b[22:26])))
	planes := binary.LittleEndian.Uint16(b[26:28])
	bpp := int(binary.LittleEndian.Uint16(b[28:30]))
	compression := binary.LittleEndian.Uint32(b[30:34])
	colorsUsed := int(binary.LittleEndian.Uint32(b[46:50]))

	if planes != 1 {
		return nil, formatErr("bmp", 26, "unsupported plane count %d", planes)
	}
	if compression != 0 {
		return nil, formatErr("bmp", 30, "unsupported BMP compression %d (only BI_RGB=0 supported)", compression)
	}
	topDown := rawHeight < 0
	height := rawHeight
	if topDown {
		height = -height
	}
	if width <= 0 || height <= 0 || width > maxTextureDim || height > maxTextureDim {
		return nil, formatErr("bmp", 18, "invalid dimensions %dx%d", width, height)
	}

	var palette [256][4]byte
	if bpp == 8 {
		nPal := colorsUsed
		if nPal == 0 || nPal > 256 {
			nPal = 256
		}
		palOff := bmpFileHeaderSize + dibSize
		if palOff+nPal*4 > len(b) {
			return nil, formatErr("bmp", int64(palOff), "truncated 8-bit palette (%d entries)", nPal)
		}
		for i := 0; i < nPal; i++ {
			p := palOff + i*4
			palette[i] = [4]byte{b[p+2], b[p+1], b[p], 255} // BGRA -> RGBA
		}
	} else if bpp != 24 && bpp != 32 {
		return nil, formatErr("bmp", 28, "unsupported BMP bit depth %d", bpp)
	}

	rowBytes := ((width*bpp + 31) / 32) * 4
	if pixelOff < bmpFileHeaderSize+dibSize || pixelOff+rowBytes*height > len(b) {
		return nil, formatErr("bmp", int64(pixelOff), "pixel data out of bounds (off=%d, need=%d, len=%d)",
			pixelOff, rowBytes*height, len(b))
	}

	out := make([]byte, width*height*4)
	for row := 0; row < height; row++ {
		dstY := row
		if !topDown {
			dstY = height - 1 - row
		}
		srcRow := b[pixelOff+row*rowBytes : pixelOff+(row+1)*rowBytes]
		dstRow := out[dstY*width*4 : (dstY+1)*width*4]
		switch bpp {
		case 8:
			for x := 0; x < width; x++ {
				c := palette[srcRow[x]]
				d := x * 4
				dstRow[d], dstRow[d+1], dstRow[d+2], dstRow[d+3] = c[0], c[1], c[2], c[3]
			}
		case 24:
			for x := 0; x < width; x++ {
				s := x * 3
				d := x * 4
				dstRow[d] = srcRow[s+2]
				dstRow[d+1] = srcRow[s+1]
				dstRow[d+2] = srcRow[s]
				dstRow[d+3] = 255
			}
		case 32:
			for x := 0; x < width; x++ {
				s := x * 4
				d := x * 4
				dstRow[d] = srcRow[s+2]
				dstRow[d+1] = srcRow[s+1]
				dstRow[d+2] = srcRow[s]
				dstRow[d+3] = srcRow[s+3]
			}
		}
	}

	return &Texture{
		Width:        width,
		Height:       height,
		Format:       FormatRGBA8,
		Mips:         []MipLevel{{Width: width, Height: height, Data: out}},
		SourceFormat: "bmp",
	}, nil
}

// MarshalBMP24 encodes top-left RGBA8 pixels into a standard bottom-up 24-bit
// BGR Windows BMP with 4-byte row padding — matching the exact format of the
// original 512x256 save preview BMPs (393,270 bytes; doc 04 §8, doc 09 §3.5).
func MarshalBMP24(width, height int, rgba []byte) ([]byte, error) {
	if width <= 0 || height <= 0 || len(rgba) < width*height*4 {
		return nil, formatErr("bmp", 0, "invalid dimensions or short RGBA buffer")
	}
	rowBytes := ((width*24 + 31) / 32) * 4
	pixSize := rowBytes * height
	const hdrSize = bmpFileHeaderSize + bmpInfoHeaderMin
	total := hdrSize + pixSize

	out := make([]byte, total)
	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(total))
	binary.LittleEndian.PutUint32(out[10:14], uint32(hdrSize))

	binary.LittleEndian.PutUint32(out[14:18], bmpInfoHeaderMin)
	binary.LittleEndian.PutUint32(out[18:22], uint32(width))
	binary.LittleEndian.PutUint32(out[22:26], uint32(height)) // positive = bottom-up
	binary.LittleEndian.PutUint16(out[26:28], 1)
	binary.LittleEndian.PutUint16(out[28:30], 24)
	binary.LittleEndian.PutUint32(out[34:38], uint32(pixSize))

	for row := 0; row < height; row++ {
		srcY := height - 1 - row
		dstOff := hdrSize + row*rowBytes
		for x := 0; x < width; x++ {
			s := (srcY*width + x) * 4
			out[dstOff+x*3] = rgba[s+2]   // B
			out[dstOff+x*3+1] = rgba[s+1] // G
			out[dstOff+x*3+2] = rgba[s]   // R
		}
	}
	return out, nil
}
