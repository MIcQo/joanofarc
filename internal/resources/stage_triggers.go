package resources

import (
	"fmt"
	"strconv"
	"strings"

	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// StageTrigger is one CreateTrigger block of a stage .stg (0x44E5F0 ->
// 0x450EA0). The sound triggers are TRIGGER_PLAY_SOUND (0x800) and
// TRIGGER_PLAY_AMB_SOUND (0x1000); position is stage-local (the original adds
// the stage node offset), Radius is the max audible radius.
type StageTrigger struct {
	Type   string
	Pos    [3]float32
	Radius float32
	Code   string // sound code (sound triggers)
	Target string // target_item (TRIGGER_PLAY_ANIMATION)
}

// IsSound reports a TRIGGER_PLAY_SOUND / TRIGGER_PLAY_AMB_SOUND trigger.
func (t StageTrigger) IsSound() bool {
	return strings.EqualFold(t.Type, "TRIGGER_PLAY_SOUND") || strings.EqualFold(t.Type, "TRIGGER_PLAY_AMB_SOUND")
}

// ParseStageTriggers extracts the CreateTrigger blocks of a .stg payload. Key
// spelling varies (x / X), so keys match case-insensitively.
func ParseStageTriggers(b []byte) ([]StageTrigger, error) {
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, fmt.Errorf("resources: parse stage triggers: %w", err)
	}
	var out []StageTrigger
	for _, bl := range blocks {
		if !strings.EqualFold(bl.Kind, "CreateTrigger") {
			continue
		}
		get := func(key string) string {
			for _, it := range bl.Items {
				if !it.Marker && strings.EqualFold(it.Key, key) {
					return strings.TrimSpace(it.Value)
				}
			}
			return ""
		}
		f := func(key string) float32 {
			v, _ := strconv.ParseFloat(get(key), 32)
			return float32(v)
		}
		out = append(out, StageTrigger{
			Type: get("trigger_type"), Pos: [3]float32{f("x"), f("y"), f("z")},
			Radius: f("radius"), Code: get("code"), Target: get("target_item"),
		})
	}
	return out, nil
}

// LoadStageTriggers reads and parses the triggers of the stage file rel
// (e.g. "map/scenario1/S1L1.stg").
func LoadStageTriggers(fsys *vfs.FS, rel string) ([]StageTrigger, error) {
	b, err := fsys.ReadFile(rel)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", rel, err)
	}
	return ParseStageTriggers(b)
}
