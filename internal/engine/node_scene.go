package engine

import (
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
		part := rendering.ShiftedNode(ss.Scene, st.Origin[0]-o[0], st.Origin[1]-o[1])
		scene.AddNode(part)
		ns.parts[st] = &nodeScene{ss: ss, part: part}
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
