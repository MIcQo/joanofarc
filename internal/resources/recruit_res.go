package resources

import (
	"fmt"
	"strconv"
	"strings"

	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// Recruit lists of unit\recruit.res (reader 0x4CA760, record 0x4CA980,
// docs/ghidra/i40 7.2): one 0xB4-byte record per RES38 entry, in file order,
// with the code (+0x02), an optional Location line (+0x2B, default the code),
// optional Level (+0xAC, default -1) and Population (+0xB0, default -1), the
// SellingRatio (+0x27) and the rows `<UNIT_TYPE> : <float> : <int>` until END
// (10-byte entries {i16 type, f32, i32} at +0x23).

// RecruitRow is one row of a recruit list. F is the float column (the
// facility row's build time in seconds: 0x46B730 stores ftol(F * 1000.0) at
// +0xBC [C dis 0x46B7AB]); N the int column (+0xB4, the enqueue's worker
// requirement in a workshop [C 0x46AB40 / 0x46A980]).
type RecruitRow struct {
	Code string
	F    float32
	N    int
}

// RecruitList is one record of recruit.res.
type RecruitList struct {
	Name         string // RES entry name
	Code         string // "Code" line (+0x02, 0x20 characters)
	Location     string // "Location" line (+0x2B), the code when absent
	Level        int    // +0xAC, -1 when absent
	Population   int    // +0xB0, -1 when absent
	SellingRatio float32
	Rows         []RecruitRow
}

// RecruitLists is recruit.res in file order; list ids are 1-based.
type RecruitLists struct {
	Lists []RecruitList
}

// LoadRecruitLists reads unit\recruit.res.
func LoadRecruitLists(fsys *vfs.FS) (*RecruitLists, error) {
	b, err := fsys.ReadFile("unit/recruit.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read unit/recruit.res: %w", err)
	}
	return ParseRecruitLists(b)
}

// ParseRecruitLists decodes a recruit.res RES38 bank.
func ParseRecruitLists(b []byte) (*RecruitLists, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: parse recruit.res container: %w", err)
	}
	out := &RecruitLists{}
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: recruit.res/%s payload: %w", e.Name, err)
		}
		out.Lists = append(out.Lists, parseRecruitList(e.Name, text.DecodeWin1252(pl)))
	}
	return out, nil
}

func parseRecruitList(name, src string) RecruitList {
	l := RecruitList{Name: name, Code: name, Level: -1, Population: -1}
	loc := ""
	for _, ln := range text.SplitLines(src) {
		ln = strings.TrimSpace(ln)
		f := strings.Split(ln, ":")
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		key := strings.ToUpper(f[0])
		switch {
		case ln == "" || key == "END" || strings.HasPrefix(key, "VERSION"):
		case len(f) == 2 && key == "CODE":
			l.Code = f[1]
		case len(f) >= 2 && key == "LOCATION":
			loc = strings.TrimSpace(ln[strings.Index(ln, ":")+1:])
		case len(f) == 2 && key == "LEVEL":
			l.Level, _ = strconv.Atoi(f[1])
		case len(f) == 2 && key == "POPULATION":
			l.Population, _ = strconv.Atoi(f[1])
		case len(f) == 2 && key == "SELLINGRATIO":
			if v, err := strconv.ParseFloat(f[1], 32); err == nil {
				l.SellingRatio = float32(v)
			}
		case len(f) == 3:
			v, _ := strconv.ParseFloat(f[1], 32)
			n, _ := strconv.Atoi(f[2])
			l.Rows = append(l.Rows, RecruitRow{Code: f[0], F: float32(v), N: n})
		}
	}
	l.Location = loc
	if l.Location == "" {
		l.Location = l.Code
	}
	return l
}

// IDByCode is 0x4CAD00: the 1-based index of the first list whose Code
// (+0x02) equals code case-insensitively (0x7C07B0), 0 when none.
func (r *RecruitLists) IDByCode(code string) int {
	if r == nil {
		return 0
	}
	for i, l := range r.Lists {
		if strings.EqualFold(l.Code, code) {
			return i + 1
		}
	}
	return 0
}

// ByID is 0x469520: the list with a 1-based id.
func (r *RecruitLists) ByID(id int) (RecruitList, bool) {
	if r == nil || id < 1 || id > len(r.Lists) {
		return RecruitList{}, false
	}
	return r.Lists[id-1], true
}
