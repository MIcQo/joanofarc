package engine

import (
	"encoding/binary"
	"math"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
)

var (
	_ gscript.FloorDropHost     = (*missionScript)(nil)
	_ gscript.PlaceGarrisonHost = (*missionScript)(nil)
)

// dropPose is the world pose of a dropped item: the translation of the item
// model's world matrix (0x60C310, matrix at node +0x58) and the angles
// 0x60C430 takes from it (0x5ACAF0 writes them to the clone's model +0xFE,
// +0x102, +0x106).
type dropPose struct {
	pos    [3]float32
	angles [3]float32
}

// itemModelPose is the world pose of the drawn model of item: the item held
// in hand slot A or B of a drawn unit takes the attach bone of that slot's
// weapon at the unit's current pose (the model node 0x65BCE0 reads at item
// +0x86 -> +0x8C). The holder is the unit whose hand slot holds the item,
// which need not be the unit the script names. The controlled hero draws
// its slot A weapon on the hero body (actorPreview.weapon). ok is false
// when no drawn model shows the item.
func (ps *playSession) itemModelPose(item int) (dropPose, bool) {
	if ps.mp == nil || ps.mp.stage == nil || ps.mp.ents == nil || item == 0 {
		return dropPose{}, false
	}
	holder, slotB := int32(0), false
	ps.mp.ents.Units.ForEachLive(func(rec int32, r *entities.Unit) {
		if holder != 0 {
			return
		}
		switch item {
		case rdI16(r.Raw[:], unitOffHandA):
			holder = rec
		case rdI16(r.Raw[:], unitOffHandB):
			holder, slotB = rec, true
		}
	})
	if holder == 0 {
		return dropPose{}, false
	}
	var world mgl32.Mat4
	found := false
	if h := ps.hero; h != nil && holder == ps.recno {
		if !slotB && h.weapon != nil && h.char != nil && h.anim != nil {
			if m, ok := animation.Attachment(h.char.Rig, h.anim.Pose(), h.weaponBone); ok {
				world, found = h.model.Mul4(mgl32.Mat4(m.Mat4())), true
			}
		}
	} else if a := ps.mp.actorByRecno(holder); a != nil && a.char != nil && a.anim != nil &&
		(slotB || !ownHandAHidden(ps.mp.ents, holder)) {
		for _, w := range a.weapons {
			if w.slotB != slotB {
				continue
			}
			if m, ok := animation.Attachment(a.char.Rig, a.anim.Pose(), w.bone); ok {
				world, found = a.model.Mul4(mgl32.Mat4(m.Mat4())), true
				break
			}
		}
	}
	if !found {
		return dropPose{}, false
	}
	t, o := world.Col(3), ps.mp.stage.Origin
	return dropPose{pos: [3]float32{t[0] + o[0], t[1] + o[1], t[2]}, angles: matrixAngles(world)}, true
}

// matrixAngles is 0x60C430 on a world matrix m (the D3D row layout of the
// original is the column layout of mgl32, so the indices are the same):
// with the X axis image not on the Z axis (|m0| or |m1| >= 1e-10, the
// doubles at 0x9D9C50 / 0x9D9C40) the angles are atan2(m1, m0),
// asin(-m2 / |X|), atan2(m6, m10); otherwise atan2(m5, m4) - pi/2 (the
// double at 0x9D74C0), asin(-m2 / |X|), 0.
func matrixAngles(m mgl32.Mat4) [3]float32 {
	f := func(i int) float64 { return float64(m[i]) }
	l := math.Sqrt(f(2)*f(2) + f(1)*f(1) + f(0)*f(0))
	pitch := 0.0
	if l != 0 {
		pitch = math.Asin(max(-1, min(1, -f(2)/l)))
	}
	if f(0) < -1e-10 || f(0) > 1e-10 || f(1) < -1e-10 || f(1) > 1e-10 {
		return [3]float32{float32(math.Atan2(f(1), f(0))), float32(pitch), float32(math.Atan2(f(6), f(10)))}
	}
	return [3]float32{float32(math.Atan2(f(5), f(4)) - math.Pi/2), float32(pitch), 0}
}

// anglesRotation is the rotation 0x5ACAF0 builds from the angles (0x60BF40:
// about Z by a, then about the rotated Y axis by b, then about the rotated
// X axis by c), as a column-vector matrix.
func anglesRotation(a [3]float32) mgl32.Mat4 {
	return mgl32.HomogRotate3DZ(a[0]).Mul4(mgl32.HomogRotate3DY(a[1])).Mul4(mgl32.HomogRotate3DX(a[2]))
}

// PlaceDroppedItem is the placement of drop_item_on_floor 0x65BCE0 for the
// clone of item: the clone lies on the floor (+0xA2 tail) at the translation
// of the item model's world matrix (0x60C310 -> 0x41FF50) with the angles
// of that matrix (0x60C430 -> 0x5ACAF0), on the stage of unit u (0x4994B0
// with u +0x335; the port has one stage). An item lying on the floor has
// its floor pose as model pose. The clone model's owner tag +8 is copied
// from the item model's: both are set by the model creation (vtable +0x1C
// -> 0x42F210: 10 for type kind 6, else 1) from the same item type, so the
// copy leaves it as it is and the port keeps no tag. [PORT] an item without
// a drawn model (the hero's slot B, a unit the port does not draw) makes the
// original read a null model; the port drops it at the unit's position with
// angles 0.
func (m *missionScript) PlaceDroppedItem(clone, item, u int) bool {
	if m == nil || m.unitsHost == nil {
		return false
	}
	it, ok := m.ents.Items.Get(int32(clone))
	ur, uok := m.ents.Units.Get(int32(u))
	src, sok := m.ents.Items.Get(int32(item))
	if !ok || !uok || !sok {
		return false
	}
	pose := dropPose{pos: [3]float32{ur.X, ur.Y, ur.Z}}
	if p, ok := m.itemPose(item); ok {
		pose = p
	} else if src.Tail != nil {
		pose = m.floorPose(int32(item), itemPos(src))
	}
	for k, v := range pose.pos {
		binary.LittleEndian.PutUint32(it.Raw[uniqueDropPos+4*k:], math.Float32bits(v))
	}
	it.Tail = new(uint16)
	it.SyncToRaw()
	if m.dropPoses == nil {
		m.dropPoses = map[int32]dropPose{}
	}
	m.dropPoses[int32(clone)] = pose
	return true
}

func (m *missionScript) itemPose(item int) (dropPose, bool) {
	if m.Game.ItemPose == nil {
		return dropPose{}, false
	}
	return m.Game.ItemPose(item)
}

// floorPose is the pose of the floor model of item rec at position pos: the
// pose a drop gave it while it still lies there (0x5ACAF0), else the item
// heading +0x62 as yaw (0x499FD0 hands it to the model through 0x5AC6A0;
// 0 unless a drop wrote it).
func (m *missionScript) floorPose(rec int32, pos [3]float32) dropPose {
	if p, ok := m.dropPoses[rec]; ok && p.pos == pos {
		return p
	}
	d := dropPose{pos: pos}
	if m.unitsHost == nil || m.ents == nil {
		return d
	}
	if it, ok := m.ents.Items.Get(rec); ok {
		d.angles[0] = rdF32(it.Raw[:], itemOffYaw)
	}
	return d
}

// PlaceGarrisons is the facility list of place p (0x4C48B0, place +0x1EE):
// the class-1 facilities owned by the place (+0x6D) in link order. The list
// is appended to at its tail by 0x4C39D0 as the facilities are created
// (0x55AE40), which is the port's recno order.
func (m *missionScript) PlaceGarrisons(p int) []gscript.PlaceGarrison {
	if m == nil || m.fac == nil {
		return nil
	}
	var out []gscript.PlaceGarrison
	for _, f := range m.fac.list {
		if f == nil || f.Place != p || f.Class != 1 {
			continue
		}
		g := gscript.PlaceGarrison{Leader: f.g.LeaderType}
		for _, e := range f.g.Queue {
			g.Counts = append(g.Counts, e.Count)
		}
		out = append(out, g)
	}
	return out
}
