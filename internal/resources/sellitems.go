package resources

import (
	"fmt"
	"strconv"
	"strings"

	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// SellEntry is one line of a shop's sell list in item\sellitem.res:
// `CODE : enabled : quantity : level` (quantity -1 = unlimited, level -1 =
// the item's own level) [S: field meaning from the shipped lists].
type SellEntry struct {
	Code     string
	Enabled  bool
	Quantity int
	Level    int
}

// SellList is a named shop list (`S3L1_POTION`, `DEFAULT`, ...).
type SellList struct {
	Code         string
	Type         string  // POTION / WEAPON, informational
	SellingRatio float32 // fraction of the price the shop pays when the player sells
	Entries      []SellEntry
}

// SellLists indexes the lists of sellitem.res by code (case-insensitive).
type SellLists struct {
	Lists  []SellList
	byCode map[string]int
}

// DefaultSellingRatio is the ratio of the DEFAULT list (0.5) used when a list
// has no SellingRatio line.
const DefaultSellingRatio = 0.5

// LoadSellLists reads item\sellitem.res.
func LoadSellLists(fsys *vfs.FS) (*SellLists, error) {
	b, err := fsys.ReadFile("item/sellitem.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read item/sellitem.res: %w", err)
	}
	return ParseSellLists(b)
}

// ParseSellLists decodes a sellitem.res RES38 bank.
func ParseSellLists(b []byte) (*SellLists, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: parse sellitem.res container: %w", err)
	}
	s := &SellLists{byCode: map[string]int{}}
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: sellitem.res/%s payload: %w", e.Name, err)
		}
		l := SellList{Code: e.Name, SellingRatio: DefaultSellingRatio}
		for _, ln := range text.SplitLines(text.DecodeWin1252(pl)) {
			ln = strings.TrimSpace(ln)
			f := strings.Split(ln, ":")
			switch {
			case ln == "" || strings.EqualFold(ln, "END") || strings.HasPrefix(strings.ToUpper(ln), "VERSION"):
			case len(f) == 2 && strings.EqualFold(strings.TrimSpace(f[0]), "Code"):
				l.Code = strings.TrimSpace(f[1])
			case len(f) == 2 && strings.EqualFold(strings.TrimSpace(f[0]), "Type"):
				l.Type = strings.TrimSpace(f[1])
			case len(f) == 2 && strings.EqualFold(strings.TrimSpace(f[0]), "SellingRatio"):
				if v, err := strconv.ParseFloat(strings.TrimSpace(f[1]), 32); err == nil {
					l.SellingRatio = float32(v)
				}
			case len(f) == 4:
				n := func(i int) int { v, _ := strconv.Atoi(strings.TrimSpace(f[i])); return v }
				l.Entries = append(l.Entries, SellEntry{Code: strings.TrimSpace(f[0]), Enabled: n(1) != 0, Quantity: n(2), Level: n(3)})
			}
		}
		s.byCode[strings.ToUpper(e.Name)] = len(s.Lists)
		s.Lists = append(s.Lists, l)
	}
	return s, nil
}

// ByCode finds a list by code (case-insensitive).
func (s *SellLists) ByCode(code string) (SellList, bool) {
	if s == nil {
		return SellList{}, false
	}
	i, ok := s.byCode[strings.ToUpper(code)]
	if !ok {
		return SellList{}, false
	}
	return s.Lists[i], true
}

// ByID returns the list with the 1-based id search_item_sell_list_by_code
// hands out (the index in file order + 1).
func (s *SellLists) ByID(id int) (SellList, bool) {
	if s == nil || id < 1 || id > len(s.Lists) {
		return SellList{}, false
	}
	return s.Lists[id-1], true
}
