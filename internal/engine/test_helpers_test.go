package engine

import (
	"bytes"
	"fmt"
	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources/vfs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

type cachedVFSEntry struct {
	once sync.Once
	fs   *vfs.FS
	err  error
}

type cachedVFSKey struct {
	installDir    string
	mediaCacheDir string
}

var (
	testVFSMu    sync.Mutex
	testVFSCache = map[cachedVFSKey]*cachedVFSEntry{}
)

func init() {
	openVFS = func(opts vfs.Options) (*vfs.FS, error) {
		dataDir := os.Getenv("JOA_DATA_DIR")
		if dataDir == "" || opts.OverrideDir != "" || opts.InstallDir != dataDir {
			return vfs.New(opts)
		}
		key := cachedVFSKey{installDir: opts.InstallDir, mediaCacheDir: opts.MediaCacheDir}
		testVFSMu.Lock()
		ent := testVFSCache[key]
		if ent == nil {
			ent = &cachedVFSEntry{}
			testVFSCache[key] = ent
		}
		testVFSMu.Unlock()
		ent.once.Do(func() {
			ent.fs, ent.err = vfs.New(opts)
			if ent.err == nil && ent.fs != nil {
				ent.fs.EnableReadCache()
			}
		})
		return ent.fs, ent.err
	}
}

// syncRecords copies the drawn units' positions into the entity records.
func (rt *aiRuntime) syncRecords() {
	org := rt.ps.mp.stage.Origin
	for _, en := range rt.ents {
		a := en.act
		if a == nil {
			continue
		}
		if u, ok := rt.ps.mp.ents.Units.Get(int32(en.rec)); ok {
			u.X, u.Y, u.Z, u.Heading = org[0]+a.pos[0], org[1]+a.pos[1], a.pos[2], a.heading
		}
	}
}

// SaveConfig writes cfg as TOML to path, creating parent directories if needed.
func SaveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("engine: mkdir config dir: %w", err)
	}
	data := MarshalTOML(cfg)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("engine: write config %q: %w", path, err)
	}
	return nil
}

// MarshalTOML formats cfg as a deterministic TOML document.
func MarshalTOML(cfg Config) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# Wars & Warriors: Joan of Arc (Go reimplementation) configuration\n\n")
	fmt.Fprintf(&buf, "[paths]\n")
	fmt.Fprintf(&buf, "data_dir = %s\n", strconv.Quote(cfg.DataDir))
	fmt.Fprintf(&buf, "override_dir = %s\n", strconv.Quote(cfg.OverrideDir))
	fmt.Fprintf(&buf, "media_cache_dir = %s\n", strconv.Quote(cfg.MediaCacheDir))
	fmt.Fprintf(&buf, "save_dir = %s\n", strconv.Quote(cfg.SaveDir))
	fmt.Fprintf(&buf, "use_install_saves = %t\n\n", cfg.UseInstallSaves)

	fmt.Fprintf(&buf, "[window]\n")
	fmt.Fprintf(&buf, "width = %d\n", cfg.Window.Width)
	fmt.Fprintf(&buf, "height = %d\n", cfg.Window.Height)
	fmt.Fprintf(&buf, "fullscreen = %t\n", cfg.Window.Fullscreen)
	fmt.Fprintf(&buf, "vsync = %t\n", cfg.Window.VSync)
	fmt.Fprintf(&buf, "resizable = %t\n\n", cfg.Window.Resizable)

	fmt.Fprintf(&buf, "[engine]\n")
	fmt.Fprintf(&buf, "log_level = %s\n", strconv.Quote(cfg.LogLevel))
	fmt.Fprintf(&buf, "fixed_tick = %t\n", cfg.FixedTick)
	fmt.Fprintf(&buf, "skip_movies = %t\n\n", cfg.SkipMovies)

	fmt.Fprintf(&buf, "[video]\n")
	fmt.Fprintf(&buf, "lightning_flash_gamma = %t\n\n", cfg.Video.LightningFlashGamma)

	fmt.Fprintf(&buf, "[devflags]\n")
	fmt.Fprintf(&buf, "mixed_vp = %t\n", cfg.DevFlags.MixedVP)
	fmt.Fprintf(&buf, "soft_vp = %t\n", cfg.DevFlags.SoftVP)
	fmt.Fprintf(&buf, "soft_bone = %t\n", cfg.DevFlags.SoftBone)
	fmt.Fprintf(&buf, "no_save_preview_pict = %t\n", cfg.DevFlags.NoSavePreviewPict)
	fmt.Fprintf(&buf, "free_world_video_memory = %t\n", cfg.DevFlags.FreeWorldVideoMemory)
	fmt.Fprintf(&buf, "super_cheat_mode = %t\n", cfg.DevFlags.SuperCheatMode)
	fmt.Fprintf(&buf, "output_bmp = %t\n", cfg.DevFlags.OutputBMP)
	fmt.Fprintf(&buf, "fast_flip = %t\n\n", cfg.DevFlags.FastFlip)

	fmt.Fprintf(&buf, "[rules]\n")
	fmt.Fprintf(&buf, "fix_original_quirks = %t\n", cfg.Rules.FixOriginalQuirks)
	fmt.Fprintf(&buf, "smooth_light_stages = %t\n", cfg.Rules.SmoothLightStages)
	fmt.Fprintf(&buf, "smooth_render = %t\n", cfg.Rules.SmoothRender)
	fmt.Fprintf(&buf, "shadow_maps = %t\n", cfg.Rules.ShadowMaps)
	fmt.Fprintf(&buf, "widescreen_ui = %t\n", cfg.Rules.WidescreenUI)
	fmt.Fprintf(&buf, "free_resolution = %t\n\n", cfg.Rules.FreeResolution)

	fmt.Fprintf(&buf, "[controls]\n")
	fmt.Fprintf(&buf, "scheme = %s\n", strconv.Quote(cfg.Controls.Scheme))
	for _, b := range cfg.Controls.Bindings {
		fmt.Fprintf(&buf, "bind = %s\n", strconv.Quote(b))
	}
	return buf.Bytes()
}

// planes returns the draw planes of every populated unit.
func (mp *missionPreview) planes(out []rendering.RenderPlane) []rendering.RenderPlane {
	return mp.culledPlanes(out, nil)
}

// Transitions returns the known successors of m via the deferred setter.
func Transitions(m Mode) []Mode { return append([]Mode(nil), modeEdges[m]...) }

// ImmediateTransitions returns the known successors of m reached through the
// immediate switch (SwitchNow).
func ImmediateTransitions(m Mode) []Mode { return append([]Mode(nil), immediateEdges[m]...) }

// skillsOf returns a copy of unit u's skill table (empty for an unknown unit).
func (h *unitsHost) skillsOf(u int) *entities.SkillTable {
	up, _ := h.ents.Units.Get(int32(u))
	return unitSkills(up)
}

// putSkills stores t as unit u's skill table.
func (h *unitsHost) putSkills(u int, t *entities.SkillTable) {
	if up, ok := h.ents.Units.Get(int32(u)); ok {
		storeUnitSkills(up, t)
	}
}
