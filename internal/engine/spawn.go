package engine

import (
	"regexp"
	"strconv"

	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// scriptStart finds where a mission script places a unit at the start, by
// reading its literal init statements:
//
//	v = FUNC("load_unit" | "add_unit", "<code>", …)
//	FUNC("set_unit_pos", v, x, y, z)
//	FUNC("set_unit_dir", v, deg)
//
// This is an interim for the play preview until the script VM (M8a) runs the
// init block itself; S1L1.sce and S3L1.sce place Joan this way (S3L1's
// position equals slot 135 of the Mission 2 autosave). Positions are world
// coordinates.
func scriptStart(fsys *vfs.FS, w *world.World, code string) (pos [3]float32, heading float32, ok bool) {
	if w == nil || w.Step == nil || w.Step.ScriptFileName == "" {
		return pos, 0, false
	}
	b, err := fsys.ReadFile("script/scenario/" + w.Step.ScriptFileName + ".sce")
	if err != nil {
		return pos, 0, false
	}
	src := string(b)
	assign := regexp.MustCompile(`(?i)(\w+)\s*=\s*FUNC\(\s*"(?:load_unit|add_unit)"\s*,\s*"` + regexp.QuoteMeta(code) + `"`)
	for _, m := range assign.FindAllStringSubmatch(src, -1) {
		v := regexp.QuoteMeta(m[1])
		num := `\s*([-+]?[\d.]+)\s*`
		posRe := regexp.MustCompile(`(?i)FUNC\(\s*"set_unit_pos"\s*,\s*` + v + `\s*,` + num + `,` + num + `,` + num + `\)`)
		pm := posRe.FindStringSubmatch(src)
		if pm == nil {
			continue
		}
		for i := 0; i < 3; i++ {
			f, err := strconv.ParseFloat(pm[i+1], 32)
			if err != nil {
				return pos, 0, false
			}
			pos[i] = float32(f)
		}
		dirRe := regexp.MustCompile(`(?i)FUNC\(\s*"set_unit_dir"\s*,\s*` + v + `\s*,` + num + `\)`)
		if dm := dirRe.FindStringSubmatch(src); dm != nil {
			if f, err := strconv.ParseFloat(dm[1], 32); err == nil {
				heading = float32(f)
			}
		}
		return pos, heading, true
	}
	return pos, 0, false
}

// snapToWalkable moves a stage-local point that is off the navigation mesh
// onto the nearest polygon's reference point and sets its ground height.
func snapToWalkable(nav *world.NavMesh, p [3]float32) ([3]float32, bool) {
	if nav == nil {
		return p, false
	}
	if poly := nav.FindPolygon(p[0], p[1], p[2], 0); poly != nil {
		p[2] = nav.PolyHeight(poly, p[0], p[1])
		return p, false
	}
	// Try the floor under the point at any height first (spawns given with a
	// rough z), then the nearest polygon.
	for _, z := range []float32{nav.GridHeight(p[0], p[1]), p[2] + 200, p[2] - 200} {
		if poly := nav.FindPolygon(p[0], p[1], z, 0); poly != nil {
			p[2] = nav.PolyHeight(poly, p[0], p[1])
			return p, true
		}
	}
	poly := nav.NearestPolygon(p[0], p[1])
	if poly == nil {
		return p, false
	}
	var sx, sy float64
	for _, v := range poly.Verts {
		sx += float64(nav.Points[v][0])
		sy += float64(nav.Points[v][1])
	}
	n := float64(len(poly.Verts))
	p[0], p[1] = float32(sx/n), float32(sy/n)
	p[2] = nav.PolyHeight(poly, p[0], p[1])
	return p, true
}
