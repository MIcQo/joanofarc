package engine

import (
	"testing"

	"joanofarc/internal/savecompat"
)

// The CONFIG.DAT hardware defaults (0x45A010) come from [engine] cpu_mhz
// when set (else the boot measurement of 0x45C040).
func TestConfigDatCPUMHz(t *testing.T) {
	var c Config
	if err := ParseTOML([]byte("[engine]\ncpu_mhz = 1200\n"), &c); err != nil || c.CPUMHz != 1200 {
		t.Fatalf("parse: %v %d", err, c.CPUMHz)
	}
	cfg := DefaultConfig()
	cfg.CPUMHz = 1200
	eng, _ := newTestEngine(t, cfg)
	if got := eng.cpuMHz(); got != 1200 {
		t.Fatalf("cpuMHz %v", got)
	}
	d := eng.configDat()
	// 1200 MHz: shadows 2, reflections on, grass on, count ((500*11)/1300+5)*100.
	if d.Raw[savecompat.ConfigOffQuality] != 2 || d.Raw[savecompat.ConfigOffWaterRefl] != 1 ||
		d.Raw[savecompat.ConfigOffGrassOn] != 1 || d.GrassDrawDistance() != 900 {
		t.Fatalf("defaults q %d refl %d grass %d count %d", d.Raw[savecompat.ConfigOffQuality],
			d.Raw[savecompat.ConfigOffWaterRefl], d.Raw[savecompat.ConfigOffGrassOn], d.GrassDrawDistance())
	}
}

// The options page's Default button (configStore.Default) and the audio
// CONFIG.DAT load use the same cached CPU clock as the front end.
func TestOptionsDefaultUsesCPUMHz(t *testing.T) {
	cfg := DefaultConfig()
	cfg.CPUMHz = 1200
	eng, _ := newTestEngine(t, cfg)
	h := &hudRuntime{e: eng}
	h.config()
	if h.sc.store.mhz != 1200 {
		t.Fatalf("store mhz %v", h.sc.store.mhz)
	}
	if got := h.sc.store.Default("ShadowLevel"); got != 2 {
		t.Fatalf("ShadowLevel default %v, want 2 at 1200 MHz", got)
	}
	if got := (&configStore{c: savecompat.DefaultConfig(0), mhz: 2000}).Default("ShadowLevel"); got != 3 {
		t.Fatalf("ShadowLevel default %v, want 3 at 2000 MHz", got)
	}
	if got := (&configStore{c: savecompat.DefaultConfig(0)}).Default("ShadowLevel"); got != 1 {
		t.Fatalf("ShadowLevel default %v, want 1 at 0 MHz", got)
	}
}
