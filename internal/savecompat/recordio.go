// Package savecompat implements byte-exact reading and writing for retail
// Joan of Arc .SAV files, Player.dat, and CONFIG.DAT using plain snapshot DTOs
// with zero dependencies on live simulation packages (ADR-003,
// docs/07-go-architecture.md §3 & §8, docs/subsystems/S12-save-load.md).
//
// In M6 this package provides record-mode primitives, the .SAV header and
// 20-section splitter, and full parse+marshal snapshot DTOs for the four
// entity sections: 7 (nations), 9 (facilities), 10 (items), and 13 (units).
// The remaining sections, Player.dat, and CONFIG.DAT land in M12.
package savecompat

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// FreeListPoison is the default 32-bit poison value written in the unwritten
// second dword of each DynArrayB free-list entry (S01 §2, S12 §3.2a).
const FreeListPoison uint32 = 0xEEEEEEEE

// FreeEntry is one 8-byte DynArrayB free-list entry on disk.
type FreeEntry struct {
	Recno  int32
	Poison uint32
}

// Reader reads Enlight's File class record-mode or raw-mode streams (S12 §2).
type Reader struct {
	b          []byte
	p          int
	recordMode bool
}

// NewReader creates a Reader over b. Pass recordMode=true for .SAV files and
// recordMode=false for raw-mode files (Player.dat, CONFIG.DAT).
func NewReader(b []byte, recordMode bool) *Reader {
	return &Reader{b: b, recordMode: recordMode}
}

// Offset returns the current byte cursor position.
func (r *Reader) Offset() int { return r.p }

// Remaining returns the number of unread bytes.
func (r *Reader) Remaining() int { return len(r.b) - r.p }

// ReadU16 reads a raw 2-byte little-endian unsigned integer (put_short / put_char).
func (r *Reader) ReadU16() (uint16, error) {
	if r.p+2 > len(r.b) {
		return 0, fmt.Errorf("savecompat: eof reading u16 at offset %d", r.p)
	}
	v := binary.LittleEndian.Uint16(r.b[r.p : r.p+2])
	r.p += 2
	return v, nil
}

// ReadI16 reads a raw 2-byte little-endian signed integer.
func (r *Reader) ReadI16() (int16, error) {
	v, err := r.ReadU16()
	return int16(v), err
}

// ReadU32 reads a raw 4-byte little-endian unsigned integer (put_long).
func (r *Reader) ReadU32() (uint32, error) {
	if r.p+4 > len(r.b) {
		return 0, fmt.Errorf("savecompat: eof reading u32 at offset %d", r.p)
	}
	v := binary.LittleEndian.Uint32(r.b[r.p : r.p+4])
	r.p += 4
	return v, nil
}

// ReadI32 reads a raw 4-byte little-endian signed integer.
func (r *Reader) ReadI32() (int32, error) {
	v, err := r.ReadU32()
	return int32(v), err
}

// ReadRec reads a schema-sized record of want bytes (S12 §2):
//   - Record mode: verifies u16 prefix equals want (or 0 when want >= 65536),
//     then returns a copy of want payload bytes.
//   - Raw mode: reads want raw bytes directly.
func (r *Reader) ReadRec(want int) ([]byte, error) {
	if want < 0 {
		return nil, fmt.Errorf("savecompat: negative record size %d at offset %d", want, r.p)
	}
	if r.recordMode {
		if r.p+2 > len(r.b) {
			return nil, fmt.Errorf("savecompat: eof reading record prefix at offset %d", r.p)
		}
		prefix := int(binary.LittleEndian.Uint16(r.b[r.p : r.p+2]))
		if want >= 0x10000 {
			if prefix != 0 {
				return nil, fmt.Errorf("savecompat: large record (%d bytes) at offset %d must have prefix 0, got %d", want, r.p, prefix)
			}
		} else if prefix != want {
			return nil, fmt.Errorf("savecompat: record at offset %d has prefix %d, schema expects %d", r.p, prefix, want)
		}
		r.p += 2
	}
	if r.p+want > len(r.b) {
		return nil, fmt.Errorf("savecompat: record of %d bytes at offset %d overruns input (%d bytes left)", want, r.p, len(r.b)-r.p)
	}
	out := make([]byte, want)
	copy(out, r.b[r.p:r.p+want])
	r.p += want
	return out, nil
}

// ReadBlock reads a write_block(p, w, h) payload (S12 §2).
// In record mode: u16 w, u16 h (or 0, 0, u32 w, u32 h when either >= 65536 or both 0) + w*h bytes.
func (r *Reader) ReadBlock() (data []byte, w, h uint32, err error) {
	if !r.recordMode {
		return nil, 0, 0, fmt.Errorf("savecompat: ReadBlock requires explicit dimensions in raw mode")
	}
	w16, err := r.ReadU16()
	if err != nil {
		return nil, 0, 0, err
	}
	h16, err := r.ReadU16()
	if err != nil {
		return nil, 0, 0, err
	}
	if w16 == 0 && h16 == 0 {
		w, err = r.ReadU32()
		if err != nil {
			return nil, 0, 0, err
		}
		h, err = r.ReadU32()
		if err != nil {
			return nil, 0, 0, err
		}
	} else {
		w, h = uint32(w16), uint32(h16)
	}
	total := uint64(w) * uint64(h)
	if total > uint64(r.Remaining()) {
		return nil, 0, 0, fmt.Errorf("savecompat: block %dx%d (%d bytes) at offset %d overruns input", w, h, total, r.p)
	}
	data = make([]byte, int(total))
	copy(data, r.b[r.p:r.p+int(total)])
	r.p += int(total)
	return data, w, h, nil
}

// ReadFreeList reads a DynArrayB trailer: put_long(count) + [rec(count*8)] (S12 §2).
func (r *Reader) ReadFreeList() ([]FreeEntry, error) {
	cnt, err := r.ReadI32()
	if err != nil {
		return nil, err
	}
	if cnt < 0 || cnt > 1_000_000 {
		return nil, fmt.Errorf("savecompat: invalid free-list count %d at offset %d", cnt, r.p-4)
	}
	if cnt == 0 {
		return nil, nil
	}
	raw, err := r.ReadRec(int(cnt) * 8)
	if err != nil {
		return nil, fmt.Errorf("free-list payload: %w", err)
	}
	out := make([]FreeEntry, cnt)
	for i := 0; i < int(cnt); i++ {
		out[i] = FreeEntry{
			Recno:  int32(binary.LittleEndian.Uint32(raw[i*8 : i*8+4])),
			Poison: binary.LittleEndian.Uint32(raw[i*8+4 : i*8+8]),
		}
	}
	return out, nil
}

// Writer encodes Enlight's File class record-mode or raw-mode streams (S12 §2).
type Writer struct {
	buf        bytes.Buffer
	recordMode bool
}

// NewWriter creates a Writer. Pass recordMode=true for .SAV files.
func NewWriter(recordMode bool) *Writer {
	return &Writer{recordMode: recordMode}
}

// Bytes returns the written byte slice.
func (w *Writer) Bytes() []byte {
	return w.buf.Bytes()
}

// WriteRaw appends raw bytes directly without any length prefix.
func (w *Writer) WriteRaw(b []byte) {
	w.buf.Write(b)
}

// PutU16 writes 2 raw little-endian bytes (put_short / put_char).
func (w *Writer) PutU16(v uint16) {
	var tmp [2]byte
	binary.LittleEndian.PutUint16(tmp[:], v)
	w.buf.Write(tmp[:])
}

// PutI16 writes a signed 16-bit little-endian integer.
func (w *Writer) PutI16(v int16) {
	w.PutU16(uint16(v))
}

// PutU32 writes 4 raw little-endian bytes (put_long).
func (w *Writer) PutU32(v uint32) {
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], v)
	w.buf.Write(tmp[:])
}

// PutI32 writes a signed 32-bit little-endian integer.
func (w *Writer) PutI32(v int32) {
	w.PutU32(uint32(v))
}

// WriteRec writes a framed record in record mode (u16 len, or 0 if len >= 65536,
// followed by payload) or raw bytes in raw mode (S12 §2).
func (w *Writer) WriteRec(payload []byte) {
	if w.recordMode {
		n := len(payload)
		if n >= 0x10000 {
			n = 0
		}
		w.PutU16(uint16(n))
	}
	w.buf.Write(payload)
}

// WriteBlock writes a 2D block per write_block(p, width, height) (S12 §2).
func (w *Writer) WriteBlock(payload []byte, width, height uint32) error {
	if uint64(len(payload)) != uint64(width)*uint64(height) {
		return fmt.Errorf("savecompat: WriteBlock payload len %d != %d*%d", len(payload), width, height)
	}
	if w.recordMode {
		if width >= 0x10000 || height >= 0x10000 || (width == 0 && height == 0) {
			w.PutU16(0)
			w.PutU16(0)
			w.PutU32(width)
			w.PutU32(height)
		} else {
			w.PutU16(uint16(width))
			w.PutU16(uint16(height))
		}
	}
	w.buf.Write(payload)
	return nil
}

// WriteFreeList writes a DynArrayB free-list trailer (S12 §2, S12 §3.2a).
func (w *Writer) WriteFreeList(entries []FreeEntry) {
	w.PutI32(int32(len(entries)))
	if len(entries) == 0 {
		return
	}
	buf := make([]byte, len(entries)*8)
	for i, e := range entries {
		binary.LittleEndian.PutUint32(buf[i*8:i*8+4], uint32(e.Recno))
		binary.LittleEndian.PutUint32(buf[i*8+4:i*8+8], e.Poison)
	}
	w.WriteRec(buf)
}

func le32(b []byte, off int) uint32 {
	return binary.LittleEndian.Uint32(b[off : off+4])
}
