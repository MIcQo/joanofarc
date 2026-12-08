package engine

import "joanofarc/internal/resources/vfs"

// DevFlags captures the developer and diagnostic switches triggered by marker
// files (*.SYS) in the original game's install root (S01 §4, doc 01 §10).
// None of these flags are required for normal play.
type DevFlags struct {
	MixedVP              bool // MIXEDVP.SYS
	SoftVP               bool // SOFTVP.SYS
	SoftBone             bool // SOFTBONE.SYS
	NoSavePreviewPict    bool // no_save_preview_pict.sys
	FreeWorldVideoMemory bool // free_world_video_memory.sys
	SuperCheatMode       bool // super_cheat_mode.sys
	OutputBMP            bool // output_bmp.sys
	FastFlip             bool // fastflip.sys (Q1.3)
}

// markerSpec maps a *.SYS marker file name to its DevFlags field.
var markerFiles = []struct {
	name string
	set  func(*DevFlags)
	get  func(DevFlags) bool
}{
	{"MIXEDVP.SYS", func(d *DevFlags) { d.MixedVP = true }, func(d DevFlags) bool { return d.MixedVP }},
	{"SOFTVP.SYS", func(d *DevFlags) { d.SoftVP = true }, func(d DevFlags) bool { return d.SoftVP }},
	{"SOFTBONE.SYS", func(d *DevFlags) { d.SoftBone = true }, func(d DevFlags) bool { return d.SoftBone }},
	{"no_save_preview_pict.sys", func(d *DevFlags) { d.NoSavePreviewPict = true }, func(d DevFlags) bool { return d.NoSavePreviewPict }},
	{"free_world_video_memory.sys", func(d *DevFlags) { d.FreeWorldVideoMemory = true }, func(d DevFlags) bool { return d.FreeWorldVideoMemory }},
	{"super_cheat_mode.sys", func(d *DevFlags) { d.SuperCheatMode = true }, func(d DevFlags) bool { return d.SuperCheatMode }},
	{"output_bmp.sys", func(d *DevFlags) { d.OutputBMP = true }, func(d DevFlags) bool { return d.OutputBMP }},
	{"fastflip.sys", func(d *DevFlags) { d.FastFlip = true }, func(d DevFlags) bool { return d.FastFlip }},
}

// DetectDevFlags checks fsys case-insensitively for the presence of the
// documented *.SYS marker files in the install root (S01 §4).
func DetectDevFlags(fsys *vfs.FS) DevFlags {
	var flags DevFlags
	if fsys == nil {
		return flags
	}
	for _, m := range markerFiles {
		if fsys.Exists(m.name) {
			m.set(&flags)
		}
	}
	return flags
}

// Merge returns the logical OR of d and other so config overrides can enable
// flags on top of detected marker files.
func (d DevFlags) Merge(other DevFlags) DevFlags {
	return DevFlags{
		MixedVP:              d.MixedVP || other.MixedVP,
		SoftVP:               d.SoftVP || other.SoftVP,
		SoftBone:             d.SoftBone || other.SoftBone,
		NoSavePreviewPict:    d.NoSavePreviewPict || other.NoSavePreviewPict,
		FreeWorldVideoMemory: d.FreeWorldVideoMemory || other.FreeWorldVideoMemory,
		SuperCheatMode:       d.SuperCheatMode || other.SuperCheatMode,
		OutputBMP:            d.OutputBMP || other.OutputBMP,
		FastFlip:             d.FastFlip || other.FastFlip,
	}
}

// ActiveNames returns the canonical marker file names for all enabled flags.
func (d DevFlags) ActiveNames() []string {
	var out []string
	for _, m := range markerFiles {
		if m.get(d) {
			out = append(out, m.name)
		}
	}
	return out
}
