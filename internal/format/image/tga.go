package image

import "encoding/binary"

const tgaHeaderSize = 18

// DecodeTGA parses Truevision TGA images covering all shipped formats
// (doc 04 §8: Type 2 uncompressed and Type 10 RLE, 16/24/32-bit, plus
// Type 3/11 greyscale). Returned RGBA8 data is normalized to top-left origin.
func DecodeTGA(b []byte) (*Texture, error) {
	if len(b) < tgaHeaderSize {
		return nil, formatErr("tga", 0, "short header: %d < %d bytes", len(b), tgaHeaderSize)
	}
	idLen := int(b[0])
	colorMapType := b[1]
	imageType := b[2]
	cmLen := int(binary.LittleEndian.Uint16(b[5:7]))
	cmEntryBits := int(b[7])
	width := int(binary.LittleEndian.Uint16(b[12:14]))
	height := int(binary.LittleEndian.Uint16(b[14:16]))
	bpp := int(b[16])
	desc := b[17]

	if width <= 0 || height <= 0 || width > maxTextureDim || height > maxTextureDim {
		return nil, formatErr("tga", 12, "invalid dimensions %dx%d", width, height)
	}

	isRLE := false
	isGray := false
	switch imageType {
	case 2: // uncompressed true-color
	case 3: // uncompressed greyscale
		isGray = true
	case 10: // RLE true-color
		isRLE = true
	case 11: // RLE greyscale
		isRLE = true
		isGray = true
	default:
		return nil, formatErr("tga", 2, "unsupported TGA image type %d", imageType)
	}

	bytesPerPx := bpp / 8
	if isGray {
		if bpp != 8 {
			return nil, formatErr("tga", 16, "unsupported greyscale bit depth %d", bpp)
		}
	} else {
		if bpp != 16 && bpp != 24 && bpp != 32 {
			return nil, formatErr("tga", 16, "unsupported true-color bit depth %d", bpp)
		}
	}

	cmSize := 0
	if colorMapType != 0 {
		cmSize = cmLen * ((cmEntryBits + 7) / 8)
	}
	off := tgaHeaderSize + idLen + cmSize
	if off > len(b) {
		return nil, formatErr("tga", int64(off), "header/ID/colormap overruns input (%d > %d)", off, len(b))
	}

	totalPx := width * height
	rawPx := make([]byte, totalPx*4)

	if !isRLE {
		need := totalPx * bytesPerPx
		if off+need > len(b) {
			return nil, formatErr("tga", int64(off), "truncated pixel data: need %d bytes, have %d", need, len(b)-off)
		}
		for i := 0; i < totalPx; i++ {
			decodeTGAPixel(b[off+i*bytesPerPx:], bytesPerPx, isGray, rawPx[i*4:i*4+4])
		}
	} else {
		pxIdx := 0
		p := off
		for pxIdx < totalPx {
			if p >= len(b) {
				return nil, formatErr("tga", int64(p), "unexpected EOF inside RLE packet")
			}
			pkt := b[p]
			p++
			count := int(pkt&0x7F) + 1
			if pxIdx+count > totalPx {
				return nil, formatErr("tga", int64(p-1), "RLE packet overflows image (%d > %d pixels)", pxIdx+count, totalPx)
			}
			if (pkt & 0x80) != 0 {
				if p+bytesPerPx > len(b) {
					return nil, formatErr("tga", int64(p), "truncated RLE run pixel")
				}
				var rgba [4]byte
				decodeTGAPixel(b[p:], bytesPerPx, isGray, rgba[:])
				p += bytesPerPx
				for k := 0; k < count; k++ {
					copy(rawPx[(pxIdx+k)*4:], rgba[:])
				}
				pxIdx += count
			} else {
				need := count * bytesPerPx
				if p+need > len(b) {
					return nil, formatErr("tga", int64(p), "truncated RLE raw packet: need %d, have %d", need, len(b)-p)
				}
				for k := 0; k < count; k++ {
					decodeTGAPixel(b[p+k*bytesPerPx:], bytesPerPx, isGray, rawPx[(pxIdx+k)*4:])
				}
				p += need
				pxIdx += count
			}
		}
	}

	// Normalize origin to top-left (bit 5 of descriptor = 1 means top-to-bottom).
	topOrigin := (desc & 0x20) != 0
	if !topOrigin {
		flipRowsRGBA(rawPx, width, height)
	}

	return &Texture{
		Width:        width,
		Height:       height,
		Format:       FormatRGBA8,
		Mips:         []MipLevel{{Width: width, Height: height, Data: rawPx}},
		SourceFormat: "tga",
	}, nil
}

func decodeTGAPixel(src []byte, bpp int, isGray bool, dst []byte) {
	if isGray {
		v := src[0]
		dst[0], dst[1], dst[2], dst[3] = v, v, v, 255
		return
	}
	switch bpp {
	case 2:
		v := binary.LittleEndian.Uint16(src[:2])
		r := uint8((v >> 10) & 0x1F)
		g := uint8((v >> 5) & 0x1F)
		bl := uint8(v & 0x1F)
		a := uint8(255)
		if (v & 0x8000) == 0 {
			a = 255
		}
		dst[0] = (r << 3) | (r >> 2)
		dst[1] = (g << 3) | (g >> 2)
		dst[2] = (bl << 3) | (bl >> 2)
		dst[3] = a
	case 3:
		dst[0] = src[2]
		dst[1] = src[1]
		dst[2] = src[0]
		dst[3] = 255
	case 4:
		dst[0] = src[2]
		dst[1] = src[1]
		dst[2] = src[0]
		dst[3] = src[3]
	}
}

func flipRowsRGBA(pix []byte, width, height int) {
	stride := width * 4
	tmp := make([]byte, stride)
	for y := 0; y < height/2; y++ {
		top := pix[y*stride : (y+1)*stride]
		bot := pix[(height-1-y)*stride : (height-y)*stride]
		copy(tmp, top)
		copy(top, bot)
		copy(bot, tmp)
	}
}

// MarshalTGA32 encodes top-left RGBA8 pixels into an uncompressed 32-bit TGA
// (type 2, bottom-left origin) for synthetic fixtures and tooling.
func MarshalTGA32(width, height int, rgba []byte) ([]byte, error) {
	if width <= 0 || height <= 0 || len(rgba) < width*height*4 {
		return nil, formatErr("tga", 0, "invalid dimensions or short RGBA buffer")
	}
	out := make([]byte, tgaHeaderSize+width*height*4)
	out[2] = 2 // uncompressed true-color
	binary.LittleEndian.PutUint16(out[12:14], uint16(width))
	binary.LittleEndian.PutUint16(out[14:16], uint16(height))
	out[16] = 32
	out[17] = 0x08 // 8 alpha bits, bottom-left origin

	dst := tgaHeaderSize
	for y := height - 1; y >= 0; y-- {
		for x := 0; x < width; x++ {
			s := (y*width + x) * 4
			out[dst] = rgba[s+2]   // B
			out[dst+1] = rgba[s+1] // G
			out[dst+2] = rgba[s]   // R
			out[dst+3] = rgba[s+3] // A
			dst += 4
		}
	}
	return out, nil
}
