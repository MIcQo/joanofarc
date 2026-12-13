package engine

import "joanofarc/internal/savecompat"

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
