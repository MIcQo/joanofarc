package resources

import (
	"fmt"
	"strings"

	"joanofarc/internal/format/dbf"
	"joanofarc/internal/format/res"
	"joanofarc/internal/resources/vfs"
)

// SpriteRow is one entry from any of the 79 sprite-atlas tables in INTERFAC.SET
// (S11 §3: MAINMENU, MAINGAME, RTSICON, OBJMENU, LFLARE, CREDITS, ...).
type SpriteRow struct {
	Bitmap   string
	Texture  string // atlas filename inside int8x6\
	SrcX1    int
	SrcY1    int
	SrcX2    int
	SrcY2    int
	Rotation int
	Width    int
	Height   int
}

// MiniInfoRow is one entry from MINIINFO (25 minimap tile definitions, S11 §3).
type MiniInfoRow struct {
	Bitmap    string
	Code      string
	ZoomLevel int
	MapRow    int
	MapCol    int
	WorldX1   int
	WorldY1   int
	WorldX2   int
	WorldY2   int
}

// InterfacSet holds all typed catalogues decoded from Resource\INTERFAC.SET (81 tables).
type InterfacSet struct {
	Header   []HeaderRow
	MiniInfo []MiniInfoRow
	// SpriteTables maps uppercased table name (e.g. "MAINGAME", "RTSICON") to rows.
	SpriteTables map[string][]SpriteRow
	// RawTables retains every parsed DBF table by uppercased name.
	RawTables map[string]*dbf.Table

	spriteIndex map[string]map[string]int
}

// LoadInterfacSet reads and decodes Resource\INTERFAC.SET from fsys.
func LoadInterfacSet(fsys *vfs.FS) (*InterfacSet, error) {
	b, err := fsys.ReadFile("Resource/INTERFAC.SET")
	if err != nil {
		return nil, fmt.Errorf("resources: read INTERFAC.SET: %w", err)
	}
	return ParseInterfacSet(b)
}

// ParseInterfacSet decodes a raw INTERFAC.SET RES13 container into typed tables.
func ParseInterfacSet(b []byte) (*InterfacSet, error) {
	c, err := res.Parse(b, res.RES13)
	if err != nil {
		return nil, fmt.Errorf("resources: parse INTERFAC.SET container: %w", err)
	}

	s := &InterfacSet{
		SpriteTables: make(map[string][]SpriteRow),
		RawTables:    make(map[string]*dbf.Table, len(c.Entries)),
		spriteIndex:  make(map[string]map[string]int),
	}

	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: INTERFAC.SET/%s payload: %w", e.Name, err)
		}
		tb, err := dbf.Parse(pl)
		if err != nil {
			return nil, fmt.Errorf("resources: INTERFAC.SET/%s dbf: %w", e.Name, err)
		}
		name := strings.ToUpper(e.Name)
		s.RawTables[name] = tb

		switch {
		case name == "HEADER":
			for i := range tb.Rows {
				r := tb.Row(i)
				if r.Deleted() {
					continue
				}
				s.Header = append(s.Header, HeaderRow{
					Code: cellStr(r, "CODE"),
					Des:  cellStr(r, "DES"),
				})
			}
		case name == "MINIINFO":
			for i := range tb.Rows {
				r := tb.Row(i)
				if r.Deleted() {
					continue
				}
				s.MiniInfo = append(s.MiniInfo, MiniInfoRow{
					Bitmap:    cellStr(r, "BITMAP"),
					Code:      cellStr(r, "CODE"),
					ZoomLevel: cellInt(r, "ZOOM_LEVEL"),
					MapRow:    cellInt(r, "MAP_ROW"),
					MapCol:    cellInt(r, "MAP_COL"),
					WorldX1:   cellInt(r, "WORLD_X1"),
					WorldY1:   cellInt(r, "WORLD_Y1"),
					WorldX2:   cellInt(r, "WORLD_X2"),
					WorldY2:   cellInt(r, "WORLD_Y2"),
				})
			}
		case tb.ColumnIndex("BITMAP") >= 0 && tb.ColumnIndex("TEXTURE") >= 0:
			rows := make([]SpriteRow, 0, len(tb.Rows))
			idx := make(map[string]int, len(tb.Rows))
			for i := range tb.Rows {
				r := tb.Row(i)
				if r.Deleted() {
					continue
				}
				row := SpriteRow{
					Bitmap:   cellStr(r, "BITMAP"),
					Texture:  cellStr(r, "TEXTURE"),
					SrcX1:    cellInt(r, "SRC_X1"),
					SrcY1:    cellInt(r, "SRC_Y1"),
					SrcX2:    cellInt(r, "SRC_X2"),
					SrcY2:    cellInt(r, "SRC_Y2"),
					Rotation: cellInt(r, "ROTATION"),
					Width:    cellInt(r, "WIDTH"),
					Height:   cellInt(r, "HEIGHT"),
				}
				idx[strings.ToUpper(row.Bitmap)] = len(rows)
				rows = append(rows, row)
			}
			s.SpriteTables[name] = rows
			s.spriteIndex[name] = idx
		}
	}
	return s, nil
}

// Sprite looks up a sprite row by table name and bitmap name (case-insensitive).
func (s *InterfacSet) Sprite(tableName, bitmapName string) (SpriteRow, bool) {
	tUp := strings.ToUpper(tableName)
	idxMap, ok := s.spriteIndex[tUp]
	if !ok {
		return SpriteRow{}, false
	}
	rowIdx, ok := idxMap[strings.ToUpper(bitmapName)]
	if !ok {
		return SpriteRow{}, false
	}
	return s.SpriteTables[tUp][rowIdx], true
}
