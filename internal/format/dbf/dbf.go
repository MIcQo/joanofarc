// Package dbf reads and writes dBase III (.DBF) tables packed inside STD.SET,
// INTERFAC.SET, and standalone files such as CURSOR.RES (docs/04-file-formats.md §3).
//
// Field values are decoded from Windows-1252 to UTF-8 at parse time (doc 02 §9.2).
// Rows may be accessed by column position or by column name (including aliases
// for the two action-table header variants noted in S04 §4.2).
package dbf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

const docSection = "doc 04 §3"

// FormatError reports a structural or invariant violation in a dBase III table.
type FormatError struct {
	File       string
	Offset     int64
	DocSection string
	Msg        string
}

func (e *FormatError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("dbf (%s) %s at offset %d: %s", e.DocSection, e.File, e.Offset, e.Msg)
	}
	return fmt.Sprintf("dbf (%s) at offset %d: %s", e.DocSection, e.Offset, e.Msg)
}

func formatErr(offset int64, format string, args ...any) error {
	return &FormatError{
		Offset:     offset,
		DocSection: docSection,
		Msg:        fmt.Sprintf(format, args...),
	}
}

// Field describes one dBase III column definition.
type Field struct {
	Name     string
	Type     byte // 'C' character, 'N' numeric
	Len      int
	Decimals int
}

// Table is a decoded dBase III table. Cell strings are UTF-8 (decoded from
// Windows-1252) and trimmed of leading spaces and trailing spaces/NULs.
type Table struct {
	Version      byte
	Year         int // 1900 + header year byte
	Month        int
	Day          int
	LangDrv      byte
	Fields       []Field
	Rows         [][]string
	Deleted      []bool
	HeaderSz     int
	RecSz        int
	HasEOFMarker bool

	colIndex map[string]int // uppercased column name -> index
}

// Parse decodes a dBase III table from b.
func Parse(b []byte) (*Table, error) {
	if len(b) < 32 {
		return nil, formatErr(0, "short header: %d < 32 bytes", len(b))
	}
	t := &Table{
		Version:  b[0],
		Year:     1900 + int(b[1]),
		Month:    int(b[2]),
		Day:      int(b[3]),
		LangDrv:  b[29],
		HeaderSz: int(binary.LittleEndian.Uint16(b[8:10])),
		RecSz:    int(binary.LittleEndian.Uint16(b[10:12])),
	}
	nRecords := uint64(binary.LittleEndian.Uint32(b[4:8]))
	if t.HeaderSz < 33 || t.HeaderSz > len(b) {
		return nil, formatErr(8, "invalid header size %d for input length %d", t.HeaderSz, len(b))
	}
	if t.RecSz < 1 {
		return nil, formatErr(10, "invalid record size %d", t.RecSz)
	}

	sum := 1
	foundTerm := false
	for p := 32; p < t.HeaderSz; p += 32 {
		if b[p] == 0x0D {
			foundTerm = true
			break
		}
		if p+32 > t.HeaderSz || p+32 > len(b) {
			return nil, formatErr(int64(p), "truncated field descriptor")
		}
		nameBytes := b[p : p+11]
		if i := bytes.IndexByte(nameBytes, 0); i >= 0 {
			nameBytes = nameBytes[:i]
		}
		f := Field{
			Name:     string(nameBytes),
			Type:     b[p+11],
			Len:      int(b[p+16]),
			Decimals: int(b[p+17]),
		}
		t.Fields = append(t.Fields, f)
		sum += f.Len
	}
	if !foundTerm {
		return nil, formatErr(int64(t.HeaderSz), "missing 0x0D field terminator before header end")
	}
	if sum != t.RecSz {
		return nil, formatErr(10, "field lengths sum (%d) != record size (%d)", sum, t.RecSz)
	}

	// Check bounds in uint64 before allocating record slices (fuzz safety).
	avail := uint64(len(b) - t.HeaderSz)
	if nRecords > avail/uint64(t.RecSz) {
		return nil, formatErr(int64(t.HeaderSz), "records overrun: need %d records * %d bytes, have %d", nRecords, t.RecSz, avail)
	}
	n := int(nRecords)
	t.Rows = make([][]string, n)
	t.Deleted = make([]bool, n)

	dec := charmap.Windows1252.NewDecoder()
	for r := 0; r < n; r++ {
		recOff := t.HeaderSz + r*t.RecSz
		rec := b[recOff : recOff+t.RecSz]
		t.Deleted[r] = rec[0] == '*'
		row := make([]string, len(t.Fields))
		p := 1
		for i, f := range t.Fields {
			raw := bytes.TrimRight(bytes.TrimLeft(rec[p:p+f.Len], " "), " \x00")
			if isASCII(raw) {
				row[i] = string(raw)
			} else {
				decoded, err := dec.Bytes(raw)
				if err != nil {
					return nil, formatErr(int64(recOff+p), "decode Windows-1252: %v", err)
				}
				row[i] = string(decoded)
			}
			p += f.Len
		}
		t.Rows[r] = row
	}

	tail := len(b) - (t.HeaderSz + n*t.RecSz)
	if tail == 1 && b[len(b)-1] == 0x1A {
		t.HasEOFMarker = true
	}
	t.buildIndex()
	return t, nil
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func (t *Table) buildIndex() {
	t.colIndex = make(map[string]int, len(t.Fields))
	for i, f := range t.Fields {
		key := strings.ToUpper(f.Name)
		if _, exists := t.colIndex[key]; !exists {
			t.colIndex[key] = i
		}
	}
}

// Tail returns the number of trailing bytes after the last record (0 or 1 for
// an optional 0x1A EOF marker in valid shipped tables).
func (t *Table) Tail(b []byte) int {
	return len(b) - (t.HeaderSz + len(t.Rows)*t.RecSz)
}

// ColumnIndex returns the 0-based column index matching the first candidate
// name found (case-insensitive), or -1 if none match.
func (t *Table) ColumnIndex(names ...string) int {
	if t.colIndex == nil {
		t.buildIndex()
	}
	for _, name := range names {
		if idx, ok := t.colIndex[strings.ToUpper(name)]; ok {
			return idx
		}
	}
	return -1
}

// Row returns a typed view of row index i.
func (t *Table) Row(i int) Row {
	return Row{table: t, index: i}
}

// Row provides typed access to a single row by column position or name.
type Row struct {
	table *Table
	index int
}

// Deleted reports whether this row has the dBase '*' deletion marker.
func (r Row) Deleted() bool {
	if r.index < 0 || r.index >= len(r.table.Deleted) {
		return false
	}
	return r.table.Deleted[r.index]
}

// String returns the cell value at column index col, or "" if out of range.
func (r Row) String(col int) string {
	if r.index < 0 || r.index >= len(r.table.Rows) {
		return ""
	}
	row := r.table.Rows[r.index]
	if col < 0 || col >= len(row) {
		return ""
	}
	return row[col]
}

// ByName returns the cell value for the first matching column name alias.
func (r Row) ByName(names ...string) (string, bool) {
	col := r.table.ColumnIndex(names...)
	if col < 0 {
		return "", false
	}
	return r.String(col), true
}

// Int parses the cell at column index col as a base-10 integer.
// Empty numeric cells evaluate to 0, matching dBase/atoi conventions.
func (r Row) Int(col int) (int, error) {
	s := r.String(col)
	if s == "" {
		return 0, nil
	}
	return strconv.Atoi(s)
}

// IntByName parses the first matching column name alias as an integer.
func (r Row) IntByName(names ...string) (int, bool, error) {
	col := r.table.ColumnIndex(names...)
	if col < 0 {
		return 0, false, nil
	}
	v, err := r.Int(col)
	return v, true, err
}

// Float parses the cell at column index col as a float64.
// Empty numeric cells evaluate to 0.
func (r Row) Float(col int) (float64, error) {
	s := r.String(col)
	if s == "" {
		return 0, nil
	}
	return strconv.ParseFloat(s, 64)
}

// FloatByName parses the first matching column name alias as a float64.
func (r Row) FloatByName(names ...string) (float64, bool, error) {
	col := r.table.ColumnIndex(names...)
	if col < 0 {
		return 0, false, nil
	}
	v, err := r.Float(col)
	return v, true, err
}

// Marshal encodes t into a standard dBase III byte image.
// Cell strings are encoded to Windows-1252; 'N' fields are right-aligned and
// 'C' fields are left-aligned with ASCII spaces.
func Marshal(t *Table) ([]byte, error) {
	if len(t.Fields) == 0 {
		return nil, formatErr(0, "cannot marshal table with no fields")
	}
	recSz := 1
	for i, f := range t.Fields {
		if len(f.Name) == 0 || len(f.Name) > 11 {
			return nil, formatErr(0, "field %d name %q invalid length", i, f.Name)
		}
		if f.Len <= 0 || f.Len > 255 {
			return nil, formatErr(0, "field %d (%s) invalid length %d", i, f.Name, f.Len)
		}
		recSz += f.Len
	}
	headerSz := 32 + 32*len(t.Fields) + 1
	total := headerSz + len(t.Rows)*recSz
	if t.HasEOFMarker {
		total++
	}

	out := make([]byte, total)
	ver := t.Version
	if ver == 0 {
		ver = 3
	}
	out[0] = ver
	if t.Year >= 1900 {
		out[1] = byte(t.Year - 1900)
	}
	out[2] = byte(t.Month)
	out[3] = byte(t.Day)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(t.Rows)))
	binary.LittleEndian.PutUint16(out[8:10], uint16(headerSz))
	binary.LittleEndian.PutUint16(out[10:12], uint16(recSz))
	out[29] = t.LangDrv

	for i, f := range t.Fields {
		p := 32 + 32*i
		copy(out[p:p+11], f.Name)
		ft := f.Type
		if ft == 0 {
			ft = 'C'
		}
		out[p+11] = ft
		out[p+16] = byte(f.Len)
		out[p+17] = byte(f.Decimals)
	}
	out[headerSz-1] = 0x0D

	enc := charmap.Windows1252.NewEncoder()
	for r, row := range t.Rows {
		if len(row) != len(t.Fields) {
			return nil, formatErr(int64(headerSz+r*recSz), "row %d has %d columns, want %d", r, len(row), len(t.Fields))
		}
		rec := out[headerSz+r*recSz : headerSz+(r+1)*recSz]
		if r < len(t.Deleted) && t.Deleted[r] {
			rec[0] = '*'
		} else {
			rec[0] = ' '
		}
		p := 1
		for i, f := range t.Fields {
			cell := rec[p : p+f.Len]
			for j := range cell {
				cell[j] = ' '
			}
			encoded, err := enc.Bytes([]byte(row[i]))
			if err != nil {
				return nil, formatErr(int64(headerSz+r*recSz+p), "encode Windows-1252 %q: %v", row[i], err)
			}
			if len(encoded) > f.Len {
				return nil, formatErr(int64(headerSz+r*recSz+p), "row %d field %s value %q (%d bytes) exceeds width %d", r, f.Name, row[i], len(encoded), f.Len)
			}
			if f.Type == 'N' {
				copy(cell[f.Len-len(encoded):], encoded)
			} else {
				copy(cell, encoded)
			}
			p += f.Len
		}
	}

	if t.HasEOFMarker {
		out[len(out)-1] = 0x1A
	}
	return out, nil
}
