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

// Trigger type bits of 0x494DC0 (record +0x00, item +0x7E, unit type +0x11C).
const (
	TriggerAttack         = 0x1
	TriggerArrowAttack    = 0x2
	TriggerFadeOut        = 0x4
	TriggerFadeIn         = 0x8
	TriggerThrow          = 0x10
	TriggerGate           = 0x20
	TriggerStoneAttack    = 0x40
	TriggerFog            = 0x80
	TriggerPlayAnimation  = 0x100
	TriggerInteract       = 0x200
	TriggerDownAttack     = 0x400
	TriggerPlaySound      = 0x800
	TriggerPlayAmbSound   = 0x1000
	TriggerExplosiveArrow = 0x2000
	TriggerExplosiveKeg   = 0x4000
)

var stageTriggerBits = map[string]uint32{
	"TRIGGER_ATTACK": TriggerAttack, "TRIGGER_ARROW_ATTACK": TriggerArrowAttack, "TRIGGER_FADEOUT": TriggerFadeOut,
	"TRIGGER_FADEIN": TriggerFadeIn, "TRIGGER_THROW": TriggerThrow, "TRIGGER_GATE": TriggerGate,
	"TRIGGER_STONE_ATTACK": TriggerStoneAttack, "TRIGGER_EXPLOSIVE_ARROW_ATTACK": TriggerExplosiveArrow,
	"TRIGGER_EXPLOSIVE_KEG_ATTACK": TriggerExplosiveKeg, "TRIGGER_FOG": TriggerFog,
	"TRIGGER_PLAY_ANIMATION": TriggerPlayAnimation, "TRIGGER_INTERACT": TriggerInteract,
	"TRIGGER_DOWN_ATTACK": TriggerDownAttack, "TRIGGER_PLAY_SOUND": TriggerPlaySound,
	"TRIGGER_PLAY_AMB_SOUND": TriggerPlayAmbSound,
}

// StageTriggerBit is 0x494DC0: the bit of a TRIGGER_* name (stricmp), 0 for
// any other text.
func StageTriggerBit(name string) uint32 {
	return stageTriggerBits[strings.ToUpper(strings.TrimSpace(name))]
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
