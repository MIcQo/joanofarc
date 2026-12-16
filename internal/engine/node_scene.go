package engine

import (
	"path"
	"slices"
	"strings"

	"joanofarc/internal/rendering"
	"joanofarc/internal/world"
)

// nodeScenes draws the loaded neighbour nodes of the world: 0x44C800 walks
// the whole node list each frame and every node with +0x43 != 0 is in the
// drawn world (its scene sectors +0x64 / +0x6C, attached on the load
// 0x4329E0 and freed by the unload 0x449780 -> 0x42AC40). The stage in
// play is the scene of the session; a neighbour's scene is loaded on its
// first draw after its node loads (sync, from the frame's actor refresh),
// moved by its origin relative to the stage in play, merged into the scene
// (rendering.Scene.AddNode) and taken out when the node unloads.
type nodeScenes struct {
	ps *playSession
	// want is the loaded neighbour set by show / hide (sim side, no GPU).
	want map[*world.Stage]bool
	// parts are the neighbours merged into the scene.
	parts map[*world.Stage]*nodeScene
	// load builds a neighbour's static stage (set by startPlay; nil in a
	// session without a render device: nothing is drawn).
	load func(st *world.Stage) (*rendering.StaticStage, error)
}

type nodeScene struct {
	ss   *rendering.StaticStage
	part *rendering.NodePart
}

func newNodeScenes(ps *playSession) *nodeScenes {
	return &nodeScenes{ps: ps, want: map[*world.Stage]bool{}, parts: map[*world.Stage]*nodeScene{}}
}

// show marks st drawn (its node loaded); the stage in play always is.
func (ns *nodeScenes) show(st *world.Stage) {
	if ns == nil || st == ns.ps.mp.stage {
		return
	}
	ns.want[st] = true
}

// hide marks st not drawn (its node unloaded).
func (ns *nodeScenes) hide(st *world.Stage) {
	if ns == nil {
		return
	}
	delete(ns.want, st)
}

// sync makes the scene's neighbour parts match the loaded set: unloaded
// nodes are taken out first, then loaded ones added in node order.
func (ns *nodeScenes) sync() {
	if ns == nil || ns.ps.pv == nil || ns.ps.pv.stage == nil {
		return
	}
	scene := ns.ps.pv.stage.Scene
	for st, p := range ns.parts {
		if !ns.want[st] {
			ns.detachObjects(p)
			scene.RemoveNode(p.part)
			p.ss.Close()
			delete(ns.parts, st)
		}
	}
	s := ns.ps.mp.stream
	if s == nil || ns.load == nil {
		return
	}
	o := ns.ps.mp.stage.Origin
	for _, n := range s.nodes {
		st := n.stage
		if !ns.want[st] || ns.parts[st] != nil {
			continue
		}
		ss, err := ns.load(st)
		if err != nil || ss == nil {
			delete(ns.want, st) // not drawable: not retried each frame
			continue
		}
		dx, dy := st.Origin[0]-o[0], st.Origin[1]-o[1]
		p := &nodeScene{ss: ss}
		ns.attachObjects(p, dx, dy)
		p.part = rendering.ShiftedNode(ss.Scene, dx, dy)
		scene.AddNode(p.part)
		ns.parts[st] = p
	}
}

// sector is the drawn (moved) scene sector called name of neighbour st; nil
// when st is not drawn or has none.
func (ns *nodeScenes) sector(st *world.Stage, name string) *rendering.Sector {
	if ns == nil {
		return nil
	}
	p := ns.parts[st]
	if p == nil {
		return nil
	}
	for _, sec := range p.part.Sectors {
		if strings.EqualFold(sec.Name, name) {
			return sec
		}
	}
	return nil
}

// drawn reports whether st's scene part is in the scene.
func (ns *nodeScenes) drawn(st *world.Stage) bool {
	return ns != nil && ns.parts[st] != nil
}

// close frees the neighbour stages.
func (ns *nodeScenes) close() {
	if ns == nil {
		return
	}
	for st, p := range ns.parts {
		if ns.ps.pv != nil {
			ns.detachObjects(p)
		}
		if ns.ps.pv != nil && ns.ps.pv.stage != nil {
			ns.ps.pv.stage.Scene.RemoveNode(p.part)
		}
		p.ss.Close()
		delete(ns.parts, st)
	}
}

// nodeStageLoader loads the static stage of a world node as the stage in
// play was loaded (stage_preview.go "stage" step): the world's .day lights
// it and the CONFIG.DAT render levels apply. Grass is not generated: the
// scene's grass system is the stage in play's.
func (e *Engine) nodeStageLoader(opts BootOptions, w *world.World) func(st *world.Stage) (*rendering.StaticStage, error) {
	return func(st *world.Stage) (*rendering.StaticStage, error) {
		shadowLv, waterLv, embm := e.missionRenderLevels(opts, true)
		ss, err := rendering.LoadStaticStage(e.Window.RenderDevice(), e.FS, rendering.StaticStageOptions{
			Stage:          st.Node.Name,
			WaterLevel:     waterLv,
			WaterEMBM:      embm,
			ShadowLevel:    shadowLv,
			TextureQuality: e.textureQuality(), SetTextureQuality: true,
			PropModel: e.stagePropModel(),
			PropDecor: e.stagePropDecor(),
			Day:       w.Day,
		})
		if err != nil {
			e.Logger.Warn("node stage not drawn", "node", st.Node.Name, "err", err)
		}
		return ss, err
	}
}

// A neighbour's rigid props are already in its sectors. Draw its
// structures from live state and its remaining animated models in the same
// frame as the main stage. Model uploads belong to the session scene.
func (ns *nodeScenes) attachObjects(n *nodeScene, dx, dy float32) {
	wo := ns.ps.pv.objs
	if wo == nil || wo.e == nil || n.ss.Stage == nil {
		return
	}
	model := wo.e.stagePropModel()
	set, cb := wo.structureSet()
	live := map[int32]bool{}
	used := map[int]bool{}
	for i, p := range n.ss.Stage.Props {
		p.X += dx
		p.Y += dy
		if set != nil {
			matched := false
			for _, s := range set.All() {
				if !strings.EqualFold(s.Name, p.ObjectName) || used[s.ID] {
					continue
				}
				l := cb.structLocal(s.Pos)
				if absf(p.X-l[0]) > 1 || absf(p.Y-l[1]) > 1 {
					continue
				}
				wo.structs = append(wo.structs, &structDraw{node: n, s: s, prop: p, pi: -1})
				live[int32(i+1)] = true
				used[s.ID] = true
				matched = true
				break
			}
			if matched {
				continue
			}
		}
		if model == nil {
			continue
		}
		f, d := model(p)
		if strings.EqualFold(path.Ext(f), ".am1") {
			if m := wo.model(f, d); m != nil {
				wo.props = append(wo.props, propDraw{node: n, prop: p, m: m, mat: propMatrix(p)})
			}
		}
	}
	// Remove only the exact placement before ShiftedNode clears local
	// prop indices. Unnamed props can share x/y (balconies above doors).
	for _, sec := range n.ss.Scene.Sectors {
		sec.Planes = slices.DeleteFunc(sec.Planes, func(p rendering.RenderPlane) bool { return live[p.Prop] })
	}
}

func (ns *nodeScenes) detachObjects(n *nodeScene) {
	if wo := ns.ps.pv.objs; wo != nil {
		wo.props = slices.DeleteFunc(wo.props, func(p propDraw) bool { return p.node == n })
		wo.structs = slices.DeleteFunc(wo.structs, func(d *structDraw) bool { return d.node == n })
	}
}
