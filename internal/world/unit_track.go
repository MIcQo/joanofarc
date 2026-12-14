package world

import (
	"math"
	"strconv"
	"strings"
)

// Unit tracks: the CreateTrackArray / CreateTrack blocks of a stage .trk file
// (loader 0x4EBB40 "d:\ww\trackres.cpp", called from the stage loader
// 0x4F2F80 through 0x4EB640 -> 0x4EBA90) [C: i53 "Unit tracks"]. They are
// node graphs: set_unit_track / unit_track_to_id name them, MOVE_ON_TRACK
// walks to their first or last node, and CART (class 9) and battering-ram
// (kind 0xB) units route over the graph (0x505DD0 -> 0x4EB810 -> 0x4D3790).

// TrackNode is one 0x54-byte track node: recno (+0), type (+4), position
// (+8, x/y with the stage origin added as float32, z raw) and the adjacency
// list (+0x14 count, +0x18 pointers; -1 = empty slot).
type TrackNode struct {
	Recno, Type int32
	Pos         [3]float32
	Adj         []int
}

// Track is one CreateTrack record (0x52 bytes): ID is its 1-based file order
// (+0), Map the map_name (+4), Code the code (+0x25), Nodes indexed by
// recno-1 (+0x4A).
type Track struct {
	ID        int
	Map, Code string
	Nodes     []TrackNode
}

// TrackSet is the stage's track set.
type TrackSet struct {
	Tracks []Track
}

// ID is 0x4EC320: the id of the first track whose code matches name
// (stricmp), 0 when none.
func (s *TrackSet) ID(name string) int {
	if s == nil {
		return 0
	}
	for i := range s.Tracks {
		if strings.EqualFold(s.Tracks[i].Code, name) {
			return s.Tracks[i].ID
		}
	}
	return 0
}

// Get is 0x49AB40: track id 1..count, else nil.
func (s *TrackSet) Get(id int) *Track {
	if s == nil || id < 1 || id > len(s.Tracks) {
		return nil
	}
	return &s.Tracks[id-1]
}

// trkTokens splits the text the way the positional readers 0x4EBB40 /
// 0x4EC240 / 0x4EBD50 see it: tokens separated by whitespace and ':', a
// trailing ';' cut.
func trkTokens(b []byte) []string {
	f := strings.FieldsFunc(string(b), func(r rune) bool {
		return r == ':' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	out := f[:0]
	for _, t := range f {
		t = strings.TrimRight(t, ";")
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ParseTrk parses a .trk file with the stage origin (ox, oy) [C: i53
// grammar]. The keys are positional (each key token is skipped and the value
// read); CreateTrackArray size 0 ends the file; tracks get ids 1, 2, ... in
// file order with no check against the size; an edge into a full adjacency
// list is dropped.
func ParseTrk(b []byte, ox, oy float32) *TrackSet {
	tok := trkTokens(b)
	i := 0
	next := func() string {
		if i < len(tok) {
			i++
			return tok[i-1]
		}
		return ""
	}
	val := func() string { next(); return next() } // skip the key, read the value
	atoi := func(s string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(s))
		return n
	}
	atof := func(s string) float64 {
		// atof reads the longest numeric prefix
		j := 0
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.' || s[j] == '-' || s[j] == '+' || s[j] == 'e' || s[j] == 'E') {
			j++
		}
		v, _ := strconv.ParseFloat(s[:j], 64)
		return v
	}
	set := &TrackSet{}
	for i < len(tok) {
		switch t := next(); {
		case strings.EqualFold(t, "CreateTrackArray"):
			next() // {
			if atoi(val()) == 0 {
				return set
			}
			next() // }
		case strings.EqualFold(t, "CreateTrack"):
			next() // {
			tr := Track{ID: len(set.Tracks) + 1}
			tr.Map, tr.Code = val(), val()
			n := atoi(val())
			if n == 0 {
				next()
			}
			for k := 0; k < n && i < len(tok); k++ {
				r := atoi(val())
				nd := TrackNode{Recno: int32(r)}
				nd.Type = int32(atoi(val()))
				nd.Pos[0] = float32(atof(val()) + float64(ox))
				nd.Pos[1] = float32(atof(val()) + float64(oy))
				nd.Pos[2] = float32(atof(val()))
				m := atoi(val())
				nd.Adj = make([]int, max(m, 0))
				for j := range nd.Adj {
					nd.Adj[j] = -1
				}
				for len(tr.Nodes) < r {
					tr.Nodes = append(tr.Nodes, TrackNode{})
				}
				if r >= 1 {
					tr.Nodes[r-1] = nd
				}
			}
			for i < len(tok) && tok[i] != "}" {
				a, b := atoi(val()), atoi(val())
				link := func(from, to int) {
					if from < 1 || from > len(tr.Nodes) || to < 1 || to > len(tr.Nodes) {
						return
					}
					adj := tr.Nodes[from-1].Adj
					for j := range adj {
						if adj[j] < 0 {
							adj[j] = to - 1
							return
						}
					}
				}
				link(a, b)
				link(b, a)
			}
			next() // }
			set.Tracks = append(set.Tracks, tr)
		}
	}
	return set
}

// snap is 0x4EC480 for one point: the node with the smallest 3-D distance
// (initial best 999999.0, ties keep the lowest index); -1 when none.
func (t *Track) snap(p [3]float32) int {
	best, bi := float32(999999.0), -1
	for i, n := range t.Nodes {
		dx, dy, dz := n.Pos[0]-p[0], n.Pos[1]-p[1], n.Pos[2]-p[2]
		if d := float32(math.Sqrt(float64(float32(dx*dx) + float32(dy*dy) + float32(dz*dz)))); d < best {
			best, bi = d, i
		}
	}
	return bi
}

// Route is the track routing of 0x4D3790 [C: i53]: snap the start and the
// goal to their nearest nodes (3-D), then search the adjacency graph with the
// A* 0x4ED040 within budget expansions: g(child) = g(parent) + dist2D(child,
// parent), h = dist2D(node, goal node) on the truncated node positions
// (0x590410 through 0x4EE2E0 / 0x4EDA90), f = g + h, the open list sorted by
// f with a new node placed before the first one with an f not smaller
// (0x45D0F0 -> 0x4EEA00: a - b < 1). A node is expanded when popped; the
// search succeeds when the goal node is popped, and a run out of budget fails
// (0x4D3790 then returns 0 and clears the list).
// It returns the node positions in travel order (start node ... goal node)
// followed by the goal point, or nil when no route was found.
//
// Tie keys [C: 0x45D0F0 -> 0x4EEA00, 0x4ED040 l.45-52/87-94, 0x4EBD50
// l.35]: the order key is (max node weight +0x4A along the path, then f);
// the weight is the node short +0x48, which the track loader leaves 0 (it
// memsets the 0x54-byte node array and writes only recno, type, x, y, z
// and the adjacency), so every key reduces to f and a new node goes before
// the first one with an f not smaller.
// [PORT] the re-parent propagation 0x4892D0 (closed nodes with children
// +0x36 > 0) is not modelled, and the endpoints and post-processing of the
// path list (0x66E640, the tail of 0x4D3790) are reduced to "nodes, then the
// goal point".
func (t *Track) Route(from, to [3]float32, budget int) [][3]float32 {
	if t == nil || len(t.Nodes) == 0 {
		return nil
	}
	s, g := t.snap(from), t.snap(to)
	if s < 0 || g < 0 {
		return nil
	}
	if s == g {
		return [][3]float32{to} // 0x4ED040 returns at once, no node [H: list = goal point]
	}
	n := len(t.Nodes)
	ip := func(i int) (int32, int32) { return int32(t.Nodes[i].Pos[0]), int32(t.Nodes[i].Pos[1]) }
	gx, gy := ip(g) // ftol of the goal node's float x, y (dis 0x4ED06A-0x4ED083)
	type st struct {
		g, h, f      int32
		parent       int
		seen, closed bool
	}
	ns := make([]st, n)
	for i := range ns {
		ns[i].parent = -1
	}
	x, y := ip(s)
	ns[s] = st{h: dist2D(gx, gy, x, y), parent: -1, seen: true}
	ns[s].f = ns[s].h
	open := []int{s}
	insert := func(k int) {
		j := 0
		for j < len(open) && ns[k].f > ns[open[j]].f {
			j++
		}
		open = append(open, 0)
		copy(open[j+1:], open[j:])
		open[j] = k
	}
	remove := func(k int) {
		for j, v := range open {
			if v == k {
				open = append(open[:j], open[j+1:]...)
				return
			}
		}
	}
	for ; len(open) > 0 && budget > 0; budget-- {
		cur := open[0]
		open = open[1:]
		if cur == g {
			var rev [][3]float32
			for k := g; k >= 0; k = ns[k].parent {
				rev = append(rev, t.Nodes[k].Pos)
			}
			out := make([][3]float32, 0, len(rev)+1)
			for k := len(rev) - 1; k >= 0; k-- {
				out = append(out, rev[k])
			}
			return append(out, to)
		}
		cx, cy := ip(cur)
		for _, c := range t.Nodes[cur].Adj {
			if c < 0 || c == ns[cur].parent {
				continue
			}
			x, y := ip(c)
			ng := ns[cur].g + dist2D(x, y, cx, cy)
			if !ns[c].seen {
				h := dist2D(gx, gy, x, y)
				ns[c] = st{g: ng, h: h, f: ng + h, parent: cur, seen: true}
				insert(c)
				continue
			}
			if ng+ns[c].h < ns[c].f {
				ns[c].g, ns[c].f, ns[c].parent = ng, ng+ns[c].h, cur
				if !ns[c].closed {
					remove(c)
					insert(c)
				}
			}
		}
		ns[cur].closed = true
	}
	return nil
}
