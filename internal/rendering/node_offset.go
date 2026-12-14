package rendering

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// NodePart is the drawn part of a neighbour world node added to a scene:
// its scene sectors, terrain batches and anti-portals moved by the node's
// origin relative to the scene's (0x44C800 draws every loaded node; one
// scene holds them all, each node in its own frame).
type NodePart struct {
	Sectors     []*Sector
	Batches     []TerrainBatch
	AntiPortals []resources.AntiPortal
}

// ShiftedNode copies the sectors, terrain batches and anti-portals of src
// moved by (dx, dy) on x and y. The meshes and textures stay src's: src
// must outlive the part.
func ShiftedNode(src *Scene, dx, dy float32) *NodePart {
	p := &NodePart{}
	if src == nil {
		return p
	}
	bySrc := make(map[*Sector]*Sector, len(src.Sectors))
	for _, sec := range src.Sectors {
		c := shiftedSector(sec, dx, dy)
		bySrc[sec] = c
		p.Sectors = append(p.Sectors, c)
	}
	if src.Terrain != nil {
		for _, b := range src.Terrain.Batches {
			c := b
			c.Offset = [2]float32{b.Offset[0] + dx, b.Offset[1] + dy}
			c.Min = shift3(b.Min, dx, dy)
			c.Max = shift3(b.Max, dx, dy)
			sec := b.Sector
			if sec == nil && b.SectorName != "" {
				sec = src.SectorByName(b.SectorName)
			}
			c.Sector = bySrc[sec]
			p.Batches = append(p.Batches, c)
		}
	}
	for _, ap := range src.AntiPortals {
		for i := range ap.Corners {
			ap.Corners[i] = shift3(ap.Corners[i], dx, dy)
		}
		ap.Pos1, ap.Pos2, ap.Center = shift3(ap.Pos1, dx, dy), shift3(ap.Pos2, dx, dy), shift3(ap.Center, dx, dy)
		p.AntiPortals = append(p.AntiPortals, ap)
	}
	return p
}

// AddNode appends part to the scene's sectors, terrain and anti-portals.
func (s *Scene) AddNode(part *NodePart) {
	if part == nil {
		return
	}
	s.Sectors = append(s.Sectors, part.Sectors...)
	if len(part.Batches) > 0 {
		if s.Terrain == nil {
			s.Terrain = &Terrain{}
		}
		s.Terrain.Batches = append(s.Terrain.Batches, part.Batches...)
	}
	s.AntiPortals = append(s.AntiPortals, part.AntiPortals...)
	s.sectorIdx = nil
}

// RemoveNode takes part's sectors, terrain batches and anti-portals out of
// the scene (they were appended by AddNode).
func (s *Scene) RemoveNode(part *NodePart) {
	if part == nil {
		return
	}
	own := make(map[*Sector]bool, len(part.Sectors))
	for _, sec := range part.Sectors {
		own[sec] = true
	}
	secs := s.Sectors[:0]
	for _, sec := range s.Sectors {
		if !own[sec] {
			secs = append(secs, sec)
		}
	}
	s.Sectors = secs
	if s.Terrain != nil && len(part.Batches) > 0 {
		// The part's batches are its own meshes (the neighbour stage's
		// uploads), whatever sector they resolve to.
		mine := make(map[platform.MeshID]bool, len(part.Batches))
		for _, b := range part.Batches {
			mine[b.Mesh] = true
		}
		bs := s.Terrain.Batches[:0]
		for _, b := range s.Terrain.Batches {
			if !mine[b.Mesh] {
				bs = append(bs, b)
			}
		}
		s.Terrain.Batches = bs
	}
	if n := len(part.AntiPortals); n > 0 {
		aps := s.AntiPortals[:0]
		skip := make(map[resources.AntiPortal]int, n)
		for _, ap := range part.AntiPortals {
			skip[ap]++
		}
		for _, ap := range s.AntiPortals {
			if skip[ap] > 0 {
				skip[ap]--
				continue
			}
			aps = append(aps, ap)
		}
		s.AntiPortals = aps
	}
	s.sectorIdx = nil
}

func shiftedSector(sec *Sector, dx, dy float32) *Sector {
	c := *sec
	c.Min, c.Max = shift3(sec.Min, dx, dy), shift3(sec.Max, dx, dy)
	c.decorMin, c.decorMax = shift3(sec.decorMin, dx, dy), shift3(sec.decorMax, dx, dy)
	t := mgl32.Translate3D(dx, dy, 0)
	c.Planes = make([]RenderPlane, len(sec.Planes))
	for i, p := range sec.Planes {
		p.Model = t.Mul4(p.Model)
		p.Prop = 0 // the boom-ray translucency indexes the scene's own .stg props
		if p.HasBounds {
			p.Min, p.Max = shift3(p.Min, dx, dy), shift3(p.Max, dx, dy)
		}
		if p.Cull[3] != 0 {
			p.Cull[0], p.Cull[1] = p.Cull[0]+dx, p.Cull[1]+dy
		}
		c.Planes[i] = p
	}
	c.Lights = make([]SectorLight, len(sec.Lights))
	for i, l := range sec.Lights {
		l.Position = shift3(l.Position, dx, dy)
		c.Lights[i] = l
	}
	return &c
}

func shift3(v [3]float32, dx, dy float32) [3]float32 {
	return [3]float32{v[0] + dx, v[1] + dy, v[2]}
}
