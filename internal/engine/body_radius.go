package engine

import (
	"math"
	"strings"

	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Body types of the physics body +4 (0x6ADBF0 / 0x442820 / 0x6AF370) that
// the wall clearance of the body move depends on (world.MoveRadius).
// The main character is type 0 (+0x102 = 0; the hero move keeps radius 0); a
// ridden horse is 7 (0x482930), which has the same radius as 6, so the rider
// link does not change the result.
const (
	bodyMain        = 0    // the main character (+0x102 = 0)
	bodyOther       = 1    // every other unit (+0x102 = 1)
	bodyHorse       = 6    // HORSE without a rider; a cart whose driver left
	bodyHorseRidden = 7    // HORSE with a rider (0x482930: +0x1E6 set)
	bodyCart        = 0x13 // CART as shown (radius 0)
)

// bodyTypeOf is the current physics body type body+4 of a unit: the creation
// type from +0x102 (0x6ADBF0: 0 main character, 1 other), overwritten by the
// unit show 0x442820 from the unit kind (specialBodyType), then re-registered
// through 0x6AF370 by the horse rider link 0x482930 (rider attached 7, removed
// 6) and the cart driver removal 0x51A8A0 (6) [C i65 6]. It only reads its
// inputs; cartFreed is the actor's latch kept by bodyWallRadius.
func bodyTypeOf(special string, hero, ridden, cartFreed bool) int {
	bt, ok := specialBodyType(special)
	switch {
	case !ok && hero:
		return bodyMain
	case !ok:
		return bodyOther
	case bt == bodyHorse && ridden:
		return bodyHorseRidden
	case bt == bodyCart && cartFreed:
		return bodyHorse
	}
	return bt
}

// specialBodyType is the unit show 0x442820 overwrite of body +4 from the
// unit kind (type +0x118, unit.res Special) [C i65 6]; ok is false for
// NORMAL / MAIN / SPECIAL, which keep the creation type 0 / 1.
func specialBodyType(special string) (int, bool) {
	switch strings.ToUpper(strings.TrimSpace(special)) {
	case "HORSE":
		return bodyHorse, true
	case "ELEPHANT":
		return 8, true
	case "CANNON":
		return 9, true
	case "FAUCONNEAU":
		return 0xA, true
	case "CROSSBOW":
		return 0xB, true
	case "ANIMAL":
		return 0xC, true
	case "SEIGE_TOWER", "SIEGE_TOWER":
		return 0xD, true
	case "BOMBARD":
		return 0xE, true
	case "TREBUCHET":
		return 0xF, true
	case "BATTERING_RAM":
		return 0x10, true
	case "AUTOBOW":
		return 0x11, true
	case "CART":
		return bodyCart, true
	}
	return 0, false
}

// bodyExtents are the body half-extents ex, ey (body +0x27E / +0x282, written
// by 0x6B08E0 from the model shape +0xB8 that the type's CollisionType +0x1C3
// sets) [C i65 6]: Sphere (r, r); Box3d per axis max(|inf|, |sup|); Cylinder
// (r, r). Unscaled. The unit.res keys are atoi'd like the type loader
// 0x525080 does [S: the Box3dInf/Sup keys are the model's +0xCC..+0xE0].
func bodyExtents(def resources.UnitDef) (ex, ey float32) {
	at := func(k string) float32 { return float32(atoiC(strings.TrimSpace(def.Raw[k]))) }
	ab := func(v float32) float32 { return float32(math.Abs(float64(v))) }
	switch strings.ToLower(strings.TrimSpace(def.Raw["collisiontype"])) {
	case "sphere":
		r := at("sphereradius")
		return r, r
	case "box3d":
		return max(ab(at("box3dinfx")), ab(at("box3dsupx"))), max(ab(at("box3dinfy")), ab(at("box3dsupy")))
	case "cylinder":
		r := at("cylinderradius")
		return r, r
	}
	return 0, 0
}

// bodyWallRadius is the wall clearance (world.Cylinder.WallRadius) of the
// body move 0x6A45A0 for a non-hero unit [C i65 6]: the body type from the
// unit kind, else 1 (AI on foot, radius 0); a cart whose driver was removed
// (0x51A8A0: cart +0x1F9 cleared) is re-registered as type 6, radius / 3.
// The driver removal is seen by polling the cart's +0x1F9 at each move
// [H: the original re-registers at the removal itself; a cart only moves while
// driven or after, so the first move after the removal sees it].
func (ps *playSession) bodyWallRadius(a *missionActor) float32 {
	if a == nil {
		return 0
	}
	bt, ok := specialBodyType(a.unit.Raw["special"])
	if !ok {
		return world.MoveRadius(bodyOther, 0, 0)
	}
	if bt == bodyCart {
		driven := false
		if ps != nil && ps.mp != nil && ps.mp.ents != nil {
			if r, found := ps.mp.ents.Units.Get(a.recno); found {
				driven = rdI32(r.Raw[:], unitOffLinkTarget) != 0
			}
		}
		switch {
		case driven:
			a.cartDriven = true
		case a.cartDriven:
			a.cartFreed = true // 0x51A8A0: driver removed -> 6, kept on a new driver
		}
		bt = bodyTypeOf(a.unit.Raw["special"], false, false, a.cartFreed)
	}
	ex, ey := bodyExtents(a.unit)
	return world.MoveRadius(bt, ex, ey)
}
