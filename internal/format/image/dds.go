package image

import (
	"encoding/binary"
	"math/bits"
)

const (
	ddsHeaderSize      = 124
	ddsPixelFormatSize = 32
	ddsTotalHeaderSize = 4 + ddsHeaderSize // "DDS " + 124-byte header

	ddpfAlphaPixels = 0x00000001
	ddpfAlpha       = 0x00000002
	ddpfFourCC      = 0x00000004
	ddpfRGB         = 0x00000040
	ddpfLuminance   = 0x00020000

	ddsCaps2Cubemap = 0x00000200
)

// DecodeDDS parses a DirectDraw Surface (.dds) file supporting all formats
// shipped with Joan of Arc (doc 04 §8):
//   - Compressed: DXT1 (including cube maps), DXT3, DXT5
//   - Uncompressed: A8R8G8B8, X8R8G8B8, A4R4G4B4, R8G8B8, R5G6B5, A1R5G5B5, L8, A8L8
func DecodeDDS(b []byte) (*Texture, error) {
	if len(b) < ddsTotalHeaderSize {
		return nil, formatErr("dds", 0, "short file: %d < %d bytes", len(b), ddsTotalHeaderSize)
	}
	if string(b[:4]) != "DDS " {
		return nil, formatErr("dds", 0, "bad magic %q, want \"DDS \"", string(b[:4]))
	}
	hdr := b[4:ddsTotalHeaderSize]
	if sz := binary.LittleEndian.Uint32(hdr[0:4]); sz != ddsHeaderSize {
		return nil, formatErr("dds", 4, "unexpected header size %d (want %d)", sz, ddsHeaderSize)
	}
	height := int(binary.LittleEndian.Uint32(hdr[8:12]))
	width := int(binary.LittleEndian.Uint32(hdr[12:16]))
	mipCount := int(binary.LittleEndian.Uint32(hdr[24:28]))
	if mipCount <= 0 {
		mipCount = 1
	}
	if width <= 0 || height <= 0 || width > maxTextureDim || height > maxTextureDim {
		return nil, formatErr("dds", 12, "invalid dimensions %dx%d", width, height)
	}
	if mipCount > 16 {
		return nil, formatErr("dds", 28, "excessive mipmap count %d", mipCount)
	}

	pf := hdr[72 : 72+ddsPixelFormatSize]
	if pfSz := binary.LittleEndian.Uint32(pf[0:4]); pfSz != ddsPixelFormatSize {
		return nil, formatErr("dds", 76, "unexpected pixel format size %d", pfSz)
	}
	pfFlags := binary.LittleEndian.Uint32(pf[4:8])
	fourCC := string(pf[8:12])
	rgbBits := int(binary.LittleEndian.Uint32(pf[12:16]))
	rMask := binary.LittleEndian.Uint32(pf[16:20])
	gMask := binary.LittleEndian.Uint32(pf[20:24])
	bMask := binary.LittleEndian.Uint32(pf[24:28])
	aMask := binary.LittleEndian.Uint32(pf[28:32])
	// Original (0x788229, i28 Q1): 16-bit, flags 0x41, alpha mask 0xF000 is
	// always A4R4G4B4 regardless of the header colour masks.
	if pfFlags == 0x41 && rgbBits == 16 && aMask == 0xF000 {
		rMask, gMask, bMask = 0x0F00, 0x00F0, 0x000F
	}

	caps2 := binary.LittleEndian.Uint32(hdr[108:112])
	isCube := (caps2 & ddsCaps2Cubemap) != 0
	numFaces := 1
	if isCube {
		numFaces = 6
	}

	var pixFmt PixelFormat
	var blockBytes int
	uncompressed := false

	switch {
	case (pfFlags & ddpfFourCC) != 0:
		switch fourCC {
		case "DXT1":
			pixFmt = FormatDXT1
			blockBytes = 8
		case "DXT3":
			pixFmt = FormatDXT3
			blockBytes = 16
		case "DXT5":
			pixFmt = FormatDXT5
			blockBytes = 16
		default:
			return nil, formatErr("dds", 84, "unsupported FourCC %q", fourCC)
		}
	case (pfFlags & (ddpfRGB | ddpfLuminance | ddpfAlpha)) != 0:
		if rgbBits != 8 && rgbBits != 16 && rgbBits != 24 && rgbBits != 32 {
			return nil, formatErr("dds", 88, "unsupported uncompressed bit count %d", rgbBits)
		}
		pixFmt = FormatRGBA8
		uncompressed = true
	default:
		return nil, formatErr("dds", 80, "unsupported pixel format flags 0x%X", pfFlags)
	}

	tex := &Texture{
		Width:        width,
		Height:       height,
		Format:       pixFmt,
		CubeMap:      isCube,
		SourceFormat: "dds",
	}

	offset := ddsTotalHeaderSize
	bytesPerPixel := rgbBits / 8

	for face := 0; face < numFaces; face++ {
		mips := make([]MipLevel, 0, mipCount)
		mw, mh := width, height
		for level := 0; level < mipCount; level++ {
			var srcSize int
			if uncompressed {
				srcSize = mw * mh * bytesPerPixel
			} else {
				bw := (mw + 3) / 4
				bh := (mh + 3) / 4
				if bw < 1 {
					bw = 1
				}
				if bh < 1 {
					bh = 1
				}
				srcSize = bw * bh * blockBytes
			}
			if offset+srcSize > len(b) {
				// Some legacy exporters set mipCount larger than actual stored
				// mips on level > 0; accept if at least level 0 decoded cleanly
				// on non-cubemaps, otherwise error.
				if level == 0 || isCube {
					return nil, formatErr("dds", int64(offset), "truncated face %d mip %d (%dx%d): need %d bytes, have %d",
						face, level, mw, mh, srcSize, len(b)-offset)
				}
				break
			}
			raw := b[offset : offset+srcSize]
			offset += srcSize

			var data []byte
			if uncompressed {
				data = convertUncompressedDDS(raw, mw, mh, bytesPerPixel, pfFlags, rMask, gMask, bMask, aMask)
			} else {
				data = make([]byte, len(raw))
				copy(data, raw)
			}
			mips = append(mips, MipLevel{Width: mw, Height: mh, Data: data})

			if mw > 1 {
				mw >>= 1
			}
			if mh > 1 {
				mh >>= 1
			}
		}
		if isCube {
			tex.Faces[face] = mips
		} else {
			tex.Mips = mips
		}
	}
	if isCube {
		tex.Mips = tex.Faces[0]
	}
	return tex, nil
}

func extractChannel(pixel, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := bits.TrailingZeros32(mask)
	width := bits.OnesCount32(mask)
	v := (pixel & mask) >> shift
	if width == 8 {
		return uint8(v)
	}
	maxVal := uint32((1 << width) - 1)
	return uint8((v*255 + maxVal/2) / maxVal)
}

func convertUncompressedDDS(raw []byte, w, h, bpp int, pfFlags, rMask, gMask, bMask, aMask uint32) []byte {
	out := make([]byte, w*h*4)
	hasAlpha := (pfFlags&(ddpfAlphaPixels|ddpfAlpha)) != 0 && aMask != 0
	isLuma := (pfFlags&ddpfLuminance) != 0 && (pfFlags&ddpfRGB) == 0

	n := w * h
	for i := 0; i < n; i++ {
		var px uint32
		off := i * bpp
		switch bpp {
		case 1:
			px = uint32(raw[off])
		case 2:
			px = uint32(binary.LittleEndian.Uint16(raw[off : off+2]))
		case 3:
			px = uint32(raw[off]) | uint32(raw[off+1])<<8 | uint32(raw[off+2])<<16
		case 4:
			px = binary.LittleEndian.Uint32(raw[off : off+4])
		}

		var r, g, bl, a uint8
		if isLuma {
			l := extractChannel(px, rMask)
			r, g, bl = l, l, l
		} else {
			r = extractChannel(px, rMask)
			g = extractChannel(px, gMask)
			bl = extractChannel(px, bMask)
		}
		if hasAlpha {
			a = extractChannel(px, aMask)
		} else {
			a = 255
		}
		dst := i * 4
		out[dst] = r
		out[dst+1] = g
		out[dst+2] = bl
		out[dst+3] = a
	}
	return out
}

// MarshalDDS encodes a 2D Texture (RGBA8, DXT1, DXT3, or DXT5) into a valid
// DDS byte slice (primarily for synthetic fixtures and tooling).
func MarshalDDS(t *Texture) ([]byte, error) {
	if t == nil || len(t.Mips) == 0 {
		return nil, formatErr("dds", 0, "cannot marshal empty texture")
	}
	var payloadSize int
	for _, m := range t.Mips {
		payloadSize += len(m.Data)
	}
	out := make([]byte, ddsTotalHeaderSize+payloadSize)
	copy(out[:4], "DDS ")
	hdr := out[4:ddsTotalHeaderSize]
	binary.LittleEndian.PutUint32(hdr[0:4], ddsHeaderSize)
	binary.LittleEndian.PutUint32(hdr[4:8], 0x1007|0x20000) // CAPS|HEIGHT|WIDTH|PIXELFORMAT|MIPMAPCOUNT
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(t.Height))
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(t.Width))
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(len(t.Mips)))

	pf := hdr[72 : 72+ddsPixelFormatSize]
	binary.LittleEndian.PutUint32(pf[0:4], ddsPixelFormatSize)
	switch t.Format {
	case FormatDXT1:
		binary.LittleEndian.PutUint32(pf[4:8], ddpfFourCC)
		copy(pf[8:12], "DXT1")
	case FormatDXT3:
		binary.LittleEndian.PutUint32(pf[4:8], ddpfFourCC)
		copy(pf[8:12], "DXT3")
	case FormatDXT5:
		binary.LittleEndian.PutUint32(pf[4:8], ddpfFourCC)
		copy(pf[8:12], "DXT5")
	case FormatRGBA8:
		binary.LittleEndian.PutUint32(pf[4:8], ddpfRGB|ddpfAlphaPixels)
		binary.LittleEndian.PutUint32(pf[12:16], 32)
		binary.LittleEndian.PutUint32(pf[16:20], 0x000000FF)
		binary.LittleEndian.PutUint32(pf[20:24], 0x0000FF00)
		binary.LittleEndian.PutUint32(pf[24:28], 0x00FF0000)
		binary.LittleEndian.PutUint32(pf[28:32], 0xFF000000)
	default:
		return nil, formatErr("dds", 0, "unsupported format %v", t.Format)
	}
	binary.LittleEndian.PutUint32(hdr[104:108], 0x1000) // DDSCAPS_TEXTURE

	off := ddsTotalHeaderSize
	for _, m := range t.Mips {
		copy(out[off:], m.Data)
		off += len(m.Data)
	}
	return out, nil
}

// decompressDXT decodes BC1/BC2/BC3 (DXT1/DXT3/DXT5) blocks into RGBA8.
func decompressDXT(w, h int, data []byte, fmtKind PixelFormat) []byte {
	out := make([]byte, w*h*4)
	bw := (w + 3) / 4
	bh := (h + 3) / 4
	blockBytes := 16
	if fmtKind == FormatDXT1 {
		blockBytes = 8
	}

	for by := 0; by < bh; by++ {
		for bx := 0; bx < bw; bx++ {
			off := (by*bw + bx) * blockBytes
			if off+blockBytes > len(data) {
				break
			}
			blk := data[off : off+blockBytes]
			var colorBlk []byte
			var alphas [16]uint8
			switch fmtKind {
			case FormatDXT1:
				colorBlk = blk
				for i := range alphas {
					alphas[i] = 255
				}
			case FormatDXT3:
				colorBlk = blk[8:16]
				for i := 0; i < 16; i++ {
					nib := (blk[i/2] >> (4 * (i % 2))) & 0x0F
					alphas[i] = nib | (nib << 4)
				}
			case FormatDXT5:
				colorBlk = blk[8:16]
				decodeDXT5Alpha(blk[0:8], &alphas)
			}

			c0 := binary.LittleEndian.Uint16(colorBlk[0:2])
			c1 := binary.LittleEndian.Uint16(colorBlk[2:4])
			var pal [4][4]uint8
			pal[0] = rgb565ToRGBA(c0)
			pal[1] = rgb565ToRGBA(c1)
			if fmtKind == FormatDXT1 && c0 <= c1 {
				pal[2] = [4]uint8{
					uint8((int(pal[0][0]) + int(pal[1][0])) / 2),
					uint8((int(pal[0][1]) + int(pal[1][1])) / 2),
					uint8((int(pal[0][2]) + int(pal[1][2])) / 2),
					255,
				}
				pal[3] = [4]uint8{0, 0, 0, 0}
			} else {
				pal[2] = [4]uint8{
					uint8((2*int(pal[0][0]) + int(pal[1][0])) / 3),
					uint8((2*int(pal[0][1]) + int(pal[1][1])) / 3),
					uint8((2*int(pal[0][2]) + int(pal[1][2])) / 3),
					255,
				}
				pal[3] = [4]uint8{
					uint8((int(pal[0][0]) + 2*int(pal[1][0])) / 3),
					uint8((int(pal[0][1]) + 2*int(pal[1][1])) / 3),
					uint8((int(pal[0][2]) + 2*int(pal[1][2])) / 3),
					255,
				}
			}

			idxBits := binary.LittleEndian.Uint32(colorBlk[4:8])
			for py := 0; py < 4; py++ {
				y := by*4 + py
				if y >= h {
					continue
				}
				for px := 0; px < 4; px++ {
					x := bx*4 + px
					if x >= w {
						continue
					}
					i := py*4 + px
					ci := (idxBits >> (2 * i)) & 0x3
					col := pal[ci]
					if fmtKind != FormatDXT1 {
						col[3] = alphas[i]
					}
					dst := (y*w + x) * 4
					out[dst] = col[0]
					out[dst+1] = col[1]
					out[dst+2] = col[2]
					out[dst+3] = col[3]
				}
			}
		}
	}
	return out
}

func rgb565ToRGBA(v uint16) [4]uint8 {
	r := uint8((v >> 11) & 0x1F)
	g := uint8((v >> 5) & 0x3F)
	b := uint8(v & 0x1F)
	return [4]uint8{
		(r << 3) | (r >> 2),
		(g << 2) | (g >> 4),
		(b << 3) | (b >> 2),
		255,
	}
}

func decodeDXT5Alpha(blk []byte, out *[16]uint8) {
	a0, a1 := blk[0], blk[1]
	var lut [8]uint8
	lut[0], lut[1] = a0, a1
	if a0 > a1 {
		for i := 1; i <= 6; i++ {
			lut[i+1] = uint8(((7-i)*int(a0) + i*int(a1)) / 7)
		}
	} else {
		for i := 1; i <= 4; i++ {
			lut[i+1] = uint8(((5-i)*int(a0) + i*int(a1)) / 5)
		}
		lut[6] = 0
		lut[7] = 255
	}
	var bits48 uint64
	for i := 0; i < 6; i++ {
		bits48 |= uint64(blk[2+i]) << (8 * i)
	}
	for i := 0; i < 16; i++ {
		out[i] = lut[(bits48>>(3*i))&0x7]
	}
}
