// Package dbf reads the dBase III tables packed inside STD.SET / INTERFAC.SET
// (src/docs/04-file-formats.md §3).
package dbf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

// Field is one column definition.
type Field struct {
	Name     string
	Type     byte // 'C' character, 'N' numeric
	Len      int
	Decimals int
}

// Table is a decoded table. Values are raw Windows-1252 bytes trimmed of
// padding; decoding to UTF-8 is the loader's job (doc 02 §9.2).
type Table struct {
	Version  byte
	Year     int // 1900-based year byte + 1900
	Month    int
	Day      int
	LangDrv  byte
	Fields   []Field
	Rows     [][]string
	Deleted  []bool
	HeaderSz int
	RecSz    int
}

// Parse decodes a dBase III table. Header: byte version, 3 bytes date,
// u32 record count, u16 header size, u16 record size, 20 reserved bytes
// (language driver at +29), then 32-byte field descriptors ended by 0x0D.
// Records start with a 1-byte deletion flag (' ' or '*').
func Parse(b []byte) (*Table, error) {
	if len(b) < 32 {
		return nil, fmt.Errorf("short")
	}
	t := &Table{Version: b[0], Year: 1900 + int(b[1]), Month: int(b[2]), Day: int(b[3]), LangDrv: b[29]}
	n := int(binary.LittleEndian.Uint32(b[4:]))
	t.HeaderSz = int(binary.LittleEndian.Uint16(b[8:]))
	t.RecSz = int(binary.LittleEndian.Uint16(b[10:]))
	sum := 1
	for p := 32; ; p += 32 {
		if p >= len(b) || p >= t.HeaderSz {
			return nil, fmt.Errorf("no field terminator before header end")
		}
		if b[p] == 0x0D {
			break
		}
		if p+32 > len(b) {
			return nil, fmt.Errorf("truncated field descriptor at %d", p)
		}
		name := b[p : p+11]
		if i := bytes.IndexByte(name, 0); i >= 0 {
			name = name[:i]
		}
		f := Field{Name: string(name), Type: b[p+11], Len: int(b[p+16]), Decimals: int(b[p+17])}
		t.Fields = append(t.Fields, f)
		sum += f.Len
	}
	if sum != t.RecSz {
		return nil, fmt.Errorf("field lengths %d != record size %d", sum, t.RecSz)
	}
	if t.HeaderSz+n*t.RecSz > len(b) {
		return nil, fmt.Errorf("records overrun: need %d have %d", t.HeaderSz+n*t.RecSz, len(b))
	}
	for r := 0; r < n; r++ {
		rec := b[t.HeaderSz+r*t.RecSz : t.HeaderSz+(r+1)*t.RecSz]
		t.Deleted = append(t.Deleted, rec[0] == '*')
		row := make([]string, len(t.Fields))
		p := 1
		for i, f := range t.Fields {
			row[i] = strings.TrimRight(strings.TrimLeft(string(rec[p:p+f.Len]), " "), " \x00")
			p += f.Len
		}
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

// Tail returns the number of bytes after the last record (an EOF marker 0x1A
// or nothing, depending on the exporter).
func (t *Table) Tail(b []byte) int { return len(b) - (t.HeaderSz + len(t.Rows)*t.RecSz) }
