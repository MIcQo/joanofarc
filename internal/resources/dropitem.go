package resources

import (
	"fmt"
	"strconv"
	"strings"

	"joanofarc/internal/format/res"
	"joanofarc/internal/resources/vfs"
)

// DropEntry is one weighted entry of a drop list (0x463AA0, entry
// {i16 item, i16 level, i32 weight}).
type DropEntry struct {
	Item   int // 1-based item type id
	Level  int
	Weight int
}

// DropList is one DROPITEM.RES list; Total is the weight sum.
type DropList struct {
	Name    string
	Entries []DropEntry
	Total   int
}

// DropLists is item/dropitem.res: the lists in file order (the 1-based list
// index is the unit type's +0x179 DropItemList) keyed by upper-case name.
type DropLists struct {
	Lists  []DropList
	byName map[string]int
}

// LoadDropLists reads item/dropitem.res ("ITEM\\DROPITEM.RES" in 0x463AA0).
func LoadDropLists(fsys *vfs.FS, items *ItemCatalogue) (*DropLists, error) {
	b, err := fsys.ReadFile("item/dropitem.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read item/dropitem.res: %w", err)
	}
	return ParseDropLists(b, items)
}

// ParseDropLists decodes a DROPITEM.RES RES38 bank. Each payload is
// "Code : NAME" followed by "<item code> : <weight>[,<level>]" lines up to
// END; an omitted level takes the item's MinLevel; unknown item codes are
// skipped.
func ParseDropLists(b []byte, items *ItemCatalogue) (*DropLists, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: parse dropitem.res: %w", err)
	}
	d := &DropLists{byName: map[string]int{}}
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: dropitem.res/%s: %w", e.Name, err)
		}
		l := DropList{Name: e.Name}
		for _, line := range strings.Split(string(pl), "\n") {
			line = strings.TrimSpace(line)
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			if strings.EqualFold(k, "Code") {
				l.Name = v
				continue
			}
			ws, lv, _ := strings.Cut(v, ",")
			w, err := strconv.Atoi(strings.TrimSpace(ws))
			if err != nil || items == nil {
				continue
			}
			id := items.IDByCode(k)
			if id == 0 {
				continue
			}
			level := items.Items[id-1].MinLevel
			if n, err := strconv.Atoi(strings.TrimSpace(lv)); err == nil {
				level = n
			}
			l.Entries = append(l.Entries, DropEntry{Item: id, Level: level, Weight: w})
			l.Total += w
		}
		d.Lists = append(d.Lists, l)
		d.byName[strings.ToUpper(l.Name)] = len(d.Lists)
	}
	return d, nil
}

// NewDropLists indexes ready-made lists (tests, tools).
func NewDropLists(lists []DropList) *DropLists {
	d := &DropLists{Lists: lists, byName: map[string]int{}}
	for i, l := range lists {
		d.byName[strings.ToUpper(l.Name)] = i + 1
	}
	return d
}

// Index is the 1-based list index of a name (0 = none: "NONE" or unknown).
func (d *DropLists) Index(name string) int {
	if d == nil {
		return 0
	}
	return d.byName[strings.ToUpper(strings.TrimSpace(name))]
}

// Draw is 0x464030: r = rand(total) + 1, then the entries from last to first
// subtract their weight and the first with r < 1 wins; an empty list draws
// nothing (item 0). rand(n) returns 0..n-1.
func (d *DropLists) Draw(index int, rand func(n int) int) (item, level int) {
	if d == nil || index < 1 || index > len(d.Lists) {
		return 0, 0
	}
	l := d.Lists[index-1]
	if l.Total <= 0 {
		return 0, 0
	}
	r := rand(l.Total) + 1
	for i := len(l.Entries) - 1; i >= 0; i-- {
		r -= l.Entries[i].Weight
		if r < 1 {
			return l.Entries[i].Item, l.Entries[i].Level
		}
	}
	return 0, 0
}
