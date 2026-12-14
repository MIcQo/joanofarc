package resources

import (
	"fmt"

	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// StageSceneCell is one scene sector a stage file creates, in file order: a
// CreateSceneSector block (0x551440) or the sector of a CreateWater block
// (0x4F5210, through the same 0x42B270). Boxes are (min x, y, z, max x, y, z)
// in the stage frame; the loader adds the stage origin to x and y.
//
// Member is sector +0x20, the box a unit position is tested against when the
// unit is linked to a sector (0x54A2C0): X1..X2, Y1..Y2, Z1..Z2, read with
// atoi. A water sector never gets one (the object is zero-filled, 0x5EF800),
// so its Member is the zero box at the world origin and Water is set: the
// stage origin must not be added to it.
//
// Bounds is sector +8 (0x5EF880), the box of the scene tree 0x5EA730: a
// sector's Member grown by 128 (0x9D7C50) on both ground axes; for water the
// rectangle centre +- WIDTH/2, LENGTH/2 at height Z (atof).
//
// Objects is the number of CreateObject blocks that precede the block in the
// file: the stage loader runs the blocks in order, so an EnlargeSceneSector
// object (0x4F3DF0) only sees the sectors created before it.
type StageSceneCell struct {
	// Name is the sector's scene_id (empty for a water sector): the name a
	// CreateLight scene_name refers to.
	Name    string
	Water   bool
	Member  [6]float32
	Bounds  [6]float32
	Objects int
}

const sceneSectorMargin = 128 // _DAT_009D7C50

// ParseStageSceneCells extracts the scene sectors of a .stg payload.
func ParseStageSceneCells(b []byte) ([]StageSceneCell, error) {
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, fmt.Errorf("resources: parse stage sectors: %w", err)
	}
	var out []StageSceneCell
	objects := 0
	for i := range blocks {
		blk := &blocks[i]
		str, f32, num := blockGetter(blk)
		switch blk.Kind {
		case "CreateObject":
			objects++
		case "CreateSceneSector":
			x1, x2 := float32(num("X1")), float32(num("X2"))
			y1, y2 := float32(num("Y1")), float32(num("Y2"))
			z1, z2 := float32(num("Z1")), float32(num("Z2"))
			out = append(out, StageSceneCell{
				Name:    str("scene_id"),
				Member:  [6]float32{x1, y1, z1, x2, y2, z2},
				Bounds:  [6]float32{x1 - sceneSectorMargin, y1 - sceneSectorMargin, z1, x2 + sceneSectorMargin, y2 + sceneSectorMargin, z2},
				Objects: objects,
			})
		case "CreateWater":
			x, y, z := f32("X"), f32("Y"), f32("Z")
			w, l := f32("WIDTH"), f32("LENGTH")
			out = append(out, StageSceneCell{
				Water:   true,
				Bounds:  [6]float32{x - w/2, y - l/2, z, w/2 + x, l/2 + y, z},
				Objects: objects,
			})
		}
	}
	return out, nil
}

// LoadStageSceneCells reads the scene sectors of the stage file rel.
func LoadStageSceneCells(fsys *vfs.FS, rel string) ([]StageSceneCell, error) {
	b, err := fsys.ReadFile(rel)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", rel, err)
	}
	return ParseStageSceneCells(b)
}
