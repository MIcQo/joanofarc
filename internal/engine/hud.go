package engine

import (
	"log/slog"
	"path"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/format/mapmarker"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// hudRuntime draws the original in-mission HUD (S11 §7.1) from the live play
// session. It is opt-in (BootOptions.HUD): the layout is 1:1 with the
// original, but the data behind some elements is not extracted yet (see the
// [H]/[U] notes in internal/ui).
type hudRuntime struct {
	assets   *resources.UIAssets
	renderer *ui.Renderer
	log      *slog.Logger

	markers []mapmarker.Marker
	enabled mapmarker.Enabled
	phase   int
	stage   string // INTERFAC tile table stem, e.g. S1L1
}

func newHUD(e *Engine, scene *rendering.Scene, mp *missionPreview) (*hudRuntime, error) {
	assets, err := resources.OpenUIAssets(e.FS, resources.QualityHigh)
	if err != nil {
		return nil, err
	}
	h := &hudRuntime{assets: assets, renderer: ui.NewRenderer(scene, assets), log: e.Logger}
	if mp != nil && mp.world != nil && mp.stage != nil {
		name := mp.stage.Node.Name
		if len(name) >= 4 {
			h.stage = strings.ToUpper(name[:4])
		}
		// map\<scenarioN>\<stage>.map; a missing file simply means no markers.
		if b, err := e.FS.ReadFile(path.Join("map", mp.world.MapDir, name+".map")); err == nil {
			if f, err := mapmarker.Parse(b); err == nil {
				h.markers = f.Markers
				h.enabled = mapmarker.NewEnabled(f)
			} else {
				e.Logger.Warn("minimap markers unreadable", "stage", name, "err", err)
			}
		}
	}
	return h, nil
}

// model fills the HUD model from the controlled hero.
func (h *hudRuntime) model(ps *playSession, dtMs int) *ui.HUDModel {
	m := &ui.HUDModel{Show: true, Scenario: ps.scenario, RTSBack: ps.rts.Active}
	script := ps.mp.script
	var hero *entities.Unit
	if script != nil {
		hero, _ = script.ents.Units.Get(ps.recno)
	} else {
		hero, _ = ps.mp.ents.Units.Get(ps.recno)
	}
	hx, hy := ps.pos[0], ps.pos[1]
	if hero != nil {
		m.Player = ui.PlayerStats{
			Portrait: "Joan1", // [H] "<unit type name>1"; only the heroine is playable here
			HP:       int(hero.HP), MaxHP: int(hero.BaseMaxHP),
			EP: int(hero.Energy), MaxEP: int(hero.MaxEnergy),
			Level: int(int16(hero.Raw[0x124]) | int16(hero.Raw[0x125])<<8),
			XP:    int(hero.XP),
			// XPPrev/XPNext need the level table 0x4A4E60 [U in Go]: no XP bar until then.
		}
		m.Slots = []ui.HeroSlot{{Portrait: "JOANC1", HP: int(hero.HP), MaxHP: int(hero.BaseMaxHP),
			Morale: int(hero.Morale), Controlled: true, Active: true}}
	}
	h.phase = (h.phase + dtMs*512/1000) % 512
	alpha := uint8(0)
	if h.phase <= 256 {
		alpha = uint8(min(h.phase, 255))
	} else {
		alpha = uint8(-h.phase)
	}
	mm := &ui.MinimapModel{Stage: h.stage, WorldW: ps.mp.stage.Size[0], WorldH: ps.mp.stage.Size[1], // [U] stage record +0x54/+0x58
		HeroX: hx, HeroY: hy, PulseAlpha: alpha}
	for _, mk := range h.markers {
		mm.Markers = append(mm.Markers, ui.MinimapMarker{Name: mk.Name, Icon: mk.Icon, Type: mk.Type,
			X: float32(mk.X), Y: float32(mk.Y), Pulse: mk.Pulsing(), Enabled: h.enabled.Get(mk.Name)})
	}
	mm.Markers = append(mm.Markers, ui.MinimapMarker{Name: "Cursor", Icon: "cursor", Type: 2, X: hx, Y: hy, Enabled: true})
	m.Minimap = mm
	return m
}

// draw queues the HUD into the scene's UI batch for this frame.
func (h *hudRuntime) draw(ps *playSession, dtMs int) {
	h.renderer.Draw(ui.BuildHUD(h.assets, ui.Default, h.model(ps, dtMs)))
}

func (h *hudRuntime) close() {
	if h != nil && h.renderer != nil {
		h.renderer.Close()
	}
}
