package entities

import "encoding/binary"

// Packed record sizes for Facility, Nation, Place, and Projectile (S06 §1, S12 §3.5).
const (
	FacilityBaseSize     = 0x75
	FacilityOffTail69Ptr = 0x69

	NationRecordSize     = 0x1545
	NationSubRecordCount = 20
	NationSubRecordSize  = 0xF4

	PlaceRecordSize      = 0x1F6
	ProjectileRecordSize = 0x6C
)

// NationListPtrCounts lists the (pointerOffset, i16CountOffset) pairs for the
// three optional raw u16 lists inside Nation.Raw (S12 §3.5).
var NationListPtrCounts = [3][2]int{
	{0x1531, 0x152D},
	{0x1539, 0x1535},
	{0x1541, 0x153D},
}

// FacilityExtraKind identifies which derived writer extends a Facility record
// in .SAV section 9 (S12 §3.5).
type FacilityExtraKind int

const (
	FacilityExtraNone     FacilityExtraKind = iota // base writer 0x4800A0 only
	FacilityExtraC7                                // + rec[0xC7] (0x480200)
	FacilityExtra2E9B                              // + rec[0x2E9B] (0x4802F0)
	FacilityExtra15ListE                           // + rec[0x15] + optional list of rec[0xE] (0x480410)
	FacilityExtra20ListsA                          // + rec[0x20] + up to 3 lists of rec[0xA] (0x480690)
)

// Facility represents a gate, wall, tower, or siege structure in facility_array
// (.SAV section 9, S06 §1, S12 §3.5).
type Facility struct {
	Class     uint16
	Raw       [FacilityBaseSize]byte
	Tail      *uint16 // present when Raw[+0x69] != 0
	ExtraKind FacilityExtraKind
	Extra     []byte     // 0xC7, 0x2E9B, 0x15, or 0x20 bytes depending on ExtraKind
	SubLists  [][][]byte // optional element lists for FacilityExtra15ListE (1) or FacilityExtra20ListsA (3)
}

// SyncToRaw ensures pointer-as-flag fields stay consistent for new facilities.
func (f *Facility) SyncToRaw() {
	if f.Tail != nil && binary.LittleEndian.Uint32(f.Raw[FacilityOffTail69Ptr:]) == 0 {
		binary.LittleEndian.PutUint32(f.Raw[FacilityOffTail69Ptr:], 1)
	}
}

// Nation represents one entry in nation_array (.SAV section 7, S06 §1, S12 §3.5).
type Nation struct {
	Raw        [NationRecordSize]byte
	SubRecords [NationSubRecordCount][NationSubRecordSize]byte
	ExtraLists [3][]uint16
}

// Place represents a named map region in place_array (.SAV section 8, S06 §1).
type Place struct {
	Raw   [PlaceRecordSize]byte
	Extra uint16
}

// Projectile represents a live thrown/fired projectile in throw_item_array
// (.SAV section 12, S06 §1).
type Projectile struct {
	Raw [ProjectileRecordSize]byte
}

// WorldEntities aggregates all live entity slot arrays for a mission.
type WorldEntities struct {
	// NationHeader is the leading u32 header of section 7 (nation_array).
	NationHeader uint32
	// Difficulty is the mission difficulty level 0..3 (Easy/Normal/Hard/VeryHard).
	Difficulty uint8
	// UnitArrayHeader holds the 9 leading u16 header values of section 13.
	UnitArrayHeader [9]uint16

	Nations     *SlotArray[Nation]
	Places      *SlotArray[Place]
	Facilities  *SlotArray[Facility]
	Items       *SlotArray[Item]
	Projectiles *SlotArray[Projectile]
	Units       *SlotArray[Unit]
}

// NewWorldEntities creates an empty set of entity arrays.
func NewWorldEntities() *WorldEntities {
	return &WorldEntities{
		Nations:     NewSlotArray[Nation](4),
		Places:      NewSlotArray[Place](16),
		Facilities:  NewSlotArray[Facility](32),
		Items:       NewSlotArray[Item](64),
		Projectiles: NewSlotArray[Projectile](16),
		Units:       NewSlotArray[Unit](128),
	}
}
