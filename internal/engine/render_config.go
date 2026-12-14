package engine

import (
	"joanofarc/internal/rendering"
	"joanofarc/internal/savecompat"
)

// renderLevelsFrom reads the CONFIG.DAT render levels used by a mission scene
// (CONFIG base 0xA57FB8, g2 Q1.5): +0x9C (0xA58054) shadow level 0..3,
// +0x9D (0xA58055) water reflection level 0..2 and +0x9E (0xA58056) bump
// water (EMBM). The hardware downgrade 0x45B240 is not applied (g6: GL
// supports every level).
func renderLevelsFrom(c *savecompat.ConfigDat) (shadow, water int, embm bool) {
	return int(c.Raw[savecompat.ConfigOffQuality]), int(c.Raw[savecompat.ConfigOffWaterRefl]),
		c.Raw[savecompat.ConfigOffBumpWater] != 0
}

// missionRenderLevels returns the scene levels of a stage load: a mission
// started for play takes them from CONFIG.DAT; the bare stage preview keeps
// the command-line values.
func (e *Engine) missionRenderLevels(opts BootOptions, mission bool) (shadow, water int, embm bool) {
	if !opts.Play || !mission || e == nil || e.fe == nil {
		return opts.ShadowLevel, opts.WaterLevel, opts.WaterEMBM
	}
	return renderLevelsFrom(e.configDat())
}

// applyMipFilter hands CONFIG +0x96 to the GL sampler: D3DTSS_MIPFILTER
// (value != 0) + 1, 2 = linear between mip levels, 1 = point (0x5FEC90).
// 0x5FEC90 is the only reader of 0xA5804E (all four image references, VA
// 0x5FED3D..0x5FEF59, lie inside it) and runs at every texture-stage filter
// switch (callers 0x6014D0 <- 0x5EE1D0, 0x5F0F80, 0x5D0570, 0x5F1CC0), so the
// original reads the byte live at draw time. The port runs it at boot and
// whenever the options persist CONFIG (persistConfig).
func (e *Engine) applyMipFilter() {
	if e == nil || e.fe == nil || e.Window == nil {
		return
	}
	dev := e.Window.RenderDevice()
	if dev == nil {
		return
	}
	dev.SetMipFilter(e.configDat().D3DMipFilter() == 2)
}

// applyLiveShadowLevel re-applies CONFIG +0x9C to the running mission scene.
// The graphics options page 0x74A700 writes 0xA58054 as soon as a shadow
// radio (cases 1..4 -> 0..3) is picked and, with a scene up (DAT_00A45F3E
// +0x6E), switches the scene shadow flag 0x5EE140(level != 0); the shadow
// pass 0x5F1CC0 reads 0xA58054 every frame. Its other call, 0x6B44E0(level+1),
// only selects the radio widget. Water reflection +0x9D and bump water +0x9E
// have no options widget (0x74A700 never writes them), so they stay as the
// stage load set them. Only a played mission takes its levels from CONFIG
// (missionRenderLevels); scene is nil otherwise.
func applyLiveShadowLevel(scene *rendering.Scene, c *savecompat.ConfigDat) {
	if scene == nil || c == nil {
		return
	}
	shadow, _, _ := renderLevelsFrom(c)
	scene.Shadows.Level = shadow
}
