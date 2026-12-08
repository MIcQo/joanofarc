package level

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// AntiPortal is one occluder quad parsed from a map\<step>.por file
// (doc 04 §4.4, §10a, doc 06 §2a). Angles HDir and VDir are stored in radians.
type AntiPortal struct {
	Corners [4][3]float32
	Pos1    [3]float32
	Pos2    [3]float32
	Center  [3]float32
	HDir    float32 // radians
	VDir    float32 // radians
}

var (
	rePorCount = regexp.MustCompile(`(?i)Anti-Portal\s+Number\s*:\s*(\d+)`)
	rePorBlock = regexp.MustCompile(`(?is)Anti-Portal\s*\{([^}]*)\}`)
	rePorTuple = regexp.MustCompile(`\(\s*([+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)\s*,\s*([+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)\s*,\s*([+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)\s*\)`)
	rePorHDir  = regexp.MustCompile(`(?i)HDir\s*:\s*([+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)`)
	rePorVDir  = regexp.MustCompile(`(?i)VDir\s*:\s*([+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)`)
)

func parseF32Str(s string) float32 {
	s = strings.TrimRight(strings.TrimSpace(s), "fF")
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		return 0
	}
	return float32(v)
}

// ParsePOR decodes a map\<step>.por anti-portal file (doc 04 §4.4).
func ParsePOR(b []byte) ([]AntiPortal, error) {
	src := string(b)
	mCount := rePorCount.FindStringSubmatch(src)
	if mCount == nil {
		if strings.TrimSpace(src) == "" {
			return nil, nil
		}
		return nil, fmt.Errorf("level/por (doc 04 §4.4): missing 'Anti-Portal Number:' header")
	}
	wantCount, err := strconv.Atoi(mCount[1])
	if err != nil || wantCount < 0 || wantCount > 100000 {
		return nil, fmt.Errorf("level/por: invalid count %q", mCount[1])
	}

	blocks := rePorBlock.FindAllStringSubmatch(src, -1)
	if len(blocks) != wantCount {
		return nil, fmt.Errorf("level/por: declared %d anti-portals, found %d blocks", wantCount, len(blocks))
	}

	out := make([]AntiPortal, 0, wantCount)
	for i, bm := range blocks {
		body := bm[1]
		tuples := rePorTuple.FindAllStringSubmatch(body, -1)
		if len(tuples) < 4 {
			return nil, fmt.Errorf("level/por: block %d has only %d vec3 tuples (need >= 4 corners)", i, len(tuples))
		}
		var ap AntiPortal
		for k := 0; k < 4; k++ {
			ap.Corners[k] = [3]float32{
				parseF32Str(tuples[k][1]),
				parseF32Str(tuples[k][2]),
				parseF32Str(tuples[k][3]),
			}
		}
		if len(tuples) >= 5 {
			ap.Pos1 = [3]float32{parseF32Str(tuples[4][1]), parseF32Str(tuples[4][2]), parseF32Str(tuples[4][3])}
		}
		if len(tuples) >= 6 {
			ap.Pos2 = [3]float32{parseF32Str(tuples[5][1]), parseF32Str(tuples[5][2]), parseF32Str(tuples[5][3])}
		}
		if len(tuples) >= 7 {
			ap.Center = [3]float32{parseF32Str(tuples[6][1]), parseF32Str(tuples[6][2]), parseF32Str(tuples[6][3])}
		} else {
			// Compute center as average of the 4 corners.
			for k := 0; k < 4; k++ {
				ap.Center[0] += ap.Corners[k][0] * 0.25
				ap.Center[1] += ap.Corners[k][1] * 0.25
				ap.Center[2] += ap.Corners[k][2] * 0.25
			}
		}
		if mh := rePorHDir.FindStringSubmatch(body); mh != nil {
			ap.HDir = parseF32Str(mh[1])
		}
		if mv := rePorVDir.FindStringSubmatch(body); mv != nil {
			ap.VDir = parseF32Str(mv[1])
		}
		out = append(out, ap)
	}
	return out, nil
}
