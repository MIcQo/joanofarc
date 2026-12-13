package entities

import (
	"encoding/binary"
	"math"
	"strings"

	"joanofarc/internal/resources"
)

// UnitRecordSize is the exact packed size of a retail unit record in .SAV
// section 13 and Player.dat (S06 §2).
const UnitRecordSize = 0x432

// Documented byte offsets inside the 0x432-byte unit record (S06 §2).
const (
	UnitOffRecno      = 0x000 // i16
	UnitOffNationID   = 0x002 // i16
	UnitOffActionPtr  = 0x005 // u32 (stale ptr)
	UnitOffPosX       = 0x00E // f32
	UnitOffPosY       = 0x012 // f32
	UnitOffPosZ       = 0x016 // f32
	UnitOffAnimPhase  = 0x01A // f32
	UnitOffHeading    = 0x01E // f32 (degrees)
	UnitOffAIType     = 0x026 // i16 (1..18; only 1..15 native, 0x5467B0)
	UnitOffTeam       = 0x031 // i16 team id (0 = none)
	UnitOffLeader     = 0x037 // i16 team leader recno (self = leader)
	UnitOffType       = 0x03B // i16 unit-type id
	UnitOffTimestamp0 = 0x02A // u32
	UnitOffFlag2E     = 0x02E // u8
	UnitOffSub33Ptr   = 0x033 // u32 (ptr-as-flag -> rec[0x58])
	// UnitOffTier is the unit tier/class int. S09 §3.4 listed it as "+0x82",
	// which is a short* index: byte offset 0x104 [C 0x501190, 0x4FD980].
	// >=3: equipment auto-heal; >=4: INVC_DUR on knock-down.
	UnitOffTier               = 0x104           // i32
	UnitOffHPRegenEnable      = 0x114           // i32 (-1 disables)
	UnitOffTimestamp1         = 0x118           // u32 HP-regen stamp
	UnitOffStateFlag          = 0x120           // i32
	UnitOffXP                 = 0x126           // i32
	UnitOffHP                 = 0x135           // i32
	UnitOffHPMirror           = 0x139           // i32 HP mirror (potions set it = new HP), NOT max HP [C 0x50B4F0, ghidra g5 Q4.5]
	UnitOffMaxHP              = UnitOffHPMirror // Deprecated alias: 0x139 is an HP mirror, not max HP
	UnitOffBaseMaxHP          = 0x13D           // i32 max-HP used by the INDANGER test [C 0x4FD980]
	UnitOffEnergy             = 0x145           // i32
	UnitOffMaxEnergy          = 0x149           // i32
	UnitOffTimestamp2         = 0x151           // u32
	UnitOffDefense            = 0x159           // i16
	UnitOffLeadership         = 0x15B           // i16
	UnitOffArmorLevel         = 0x15D           // i16
	UnitOffArmorID            = 0x15F           // i16 armour item id, 1-based into the item table, 0 none [C i67 Q2]
	UnitOffMorale             = 0x163           // i16
	UnitOffCritFlag           = 0x1B4           // u8
	UnitOffCritCount          = 0x1B5           // i16
	UnitOffCritKills          = 0x1B7           // i16
	UnitOffEquipmentPtr       = 0x1C1           // u32 (ptr-as-flag -> equipment)
	UnitOffStability          = 0x1CB           // i16 knock-down stability meter 0..100 [C 0x4FEA80]
	UnitOffTimestamp3         = 0x1CD           // u32 stability-regen stamp (1000 ms) [C 0x52C490]
	UnitOffFellLock           = 0x1D1           // i32 knock-down lock [C 0x501190]
	UnitOffInvincibilityTimer = 0x1DD           // i32
	UnitOffClimbIdleTimestamp = 0x20F           // u32
	UnitOffEnergyAtkLock      = 0x23F           // i32 energy-attack lockout [C 0x437910]
	UnitOffForceThink         = 0x247           // i16 think-every-tick flag [C 0x49D810]
	UnitOffScriptObj          = 0x299           // ptr fallback for non-native AI types
	UnitOffNextThink          = 0x29D           // u32 next AI think stamp [C 0x49D810]
	UnitOffActionID           = 0x215           // i16
	UnitOffExtra2A1Ptr        = 0x2A1           // u32 (ptr-as-flag -> counted 0x21)
	UnitOffTask               = 0x2A5           // i32 current task (0 = inherit leader's)
	UnitOffTaskP1             = 0x2AA           // i32
	UnitOffTaskP2             = 0x2AE           // i32
	UnitOffTaskP3             = 0x2B2           // i32
	UnitOffTarget             = 0x2D7           // i16 current target recno
	UnitOffAIAttackChance     = 0x2DF           // i16
	UnitOffTail335Ptr         = 0x335           // u32 (ptr-as-flag -> put_short)
)

// CountedBlock holds a framed header record + N framed element records
// (used by unit sub-records at +0x2A1 and the two 0x24 tails, S12 §3.5).
type CountedBlock struct {
	Head  []byte
	Items [][]byte
}

// Unit represents a live game unit with typed known fields (S06 §2) backed by
// a raw 0x432-byte shadow so unknown and stale-pointer bytes round-trip
// byte-exactly (doc 07 §7, doc 08 M6).
type Unit struct {
	// Typed known fields (synchronized with Raw via SyncFromRaw / SyncToRaw).
	Recno              int16
	NationID           int16
	X, Y, Z            float32
	AnimPhase          float32
	Heading            float32 // degrees
	AIType             int16   // 1..18 (S09 §4)
	Timestamps         [4]uint32
	StateFlag          int32
	XP                 int32
	HP                 int32
	MaxHP              int32 // Raw +0x139: HP mirror (NOT max HP); name kept for API compat
	BaseMaxHP          int32 // Raw +0x13D: max HP used by INDANGER test
	Energy             int32
	MaxEnergy          int32
	Defense            int16
	Leadership         int16
	ArmorLevel         int16
	Morale             int16
	CritFlag           uint8
	CritCount          int16
	CritKills          int16
	InvincibilityTimer int32
	ClimbIdleTimestamp uint32
	ActionID           int16
	AIAttackChance     int16

	// Equipment is non-nil for heroes (when Raw[+0x1C1] != 0).
	Equipment *Equipment

	// Sub-record shadows matching S12 §3.5 element writer 0x47DBE0.
	Sub33      *[0x58]byte     // present when Raw[+0x33] != 0
	Sub3B      [0x3B]byte      // always present
	SubPtr4    [4]byte         // 0x47E640 pointer record
	SubPtr4Arr [][8]byte       // present when SubPtr4 != 0
	Extra2A1   *CountedBlock   // present when Raw[+0x2A1] != 0 (head/elem 0x21)
	KLongs     []uint32        // 2*K raw longs from unit type table +0x1AD
	Tail24     [2]CountedBlock // two counted 0x24 blocks (0x47F1E0)
	Tail335    *uint16         // present when Raw[+0x335] != 0

	// Raw holds the exact 0x432-byte packed retail image shadow.
	Raw [UnitRecordSize]byte
}

// SyncFromRaw decodes all known typed fields from u.Raw.
func (u *Unit) SyncFromRaw() {
	b := u.Raw[:]
	u.Recno = int16(binary.LittleEndian.Uint16(b[UnitOffRecno:]))
	u.NationID = int16(binary.LittleEndian.Uint16(b[UnitOffNationID:]))
	u.X = math.Float32frombits(binary.LittleEndian.Uint32(b[UnitOffPosX:]))
	u.Y = math.Float32frombits(binary.LittleEndian.Uint32(b[UnitOffPosY:]))
	u.Z = math.Float32frombits(binary.LittleEndian.Uint32(b[UnitOffPosZ:]))
	u.AnimPhase = math.Float32frombits(binary.LittleEndian.Uint32(b[UnitOffAnimPhase:]))
	u.Heading = math.Float32frombits(binary.LittleEndian.Uint32(b[UnitOffHeading:]))
	u.AIType = int16(binary.LittleEndian.Uint16(b[UnitOffAIType:]))
	u.Timestamps[0] = binary.LittleEndian.Uint32(b[UnitOffTimestamp0:])
	u.Timestamps[1] = binary.LittleEndian.Uint32(b[UnitOffTimestamp1:])
	u.Timestamps[2] = binary.LittleEndian.Uint32(b[UnitOffTimestamp2:])
	u.Timestamps[3] = binary.LittleEndian.Uint32(b[UnitOffTimestamp3:])
	u.StateFlag = int32(binary.LittleEndian.Uint32(b[UnitOffStateFlag:]))
	u.XP = int32(binary.LittleEndian.Uint32(b[UnitOffXP:]))
	u.HP = int32(binary.LittleEndian.Uint32(b[UnitOffHP:]))
	u.MaxHP = int32(binary.LittleEndian.Uint32(b[UnitOffMaxHP:]))
	u.BaseMaxHP = int32(binary.LittleEndian.Uint32(b[UnitOffBaseMaxHP:]))
	u.Energy = int32(binary.LittleEndian.Uint32(b[UnitOffEnergy:]))
	u.MaxEnergy = int32(binary.LittleEndian.Uint32(b[UnitOffMaxEnergy:]))
	u.Defense = int16(binary.LittleEndian.Uint16(b[UnitOffDefense:]))
	u.Leadership = int16(binary.LittleEndian.Uint16(b[UnitOffLeadership:]))
	u.ArmorLevel = int16(binary.LittleEndian.Uint16(b[UnitOffArmorLevel:]))
	u.Morale = int16(binary.LittleEndian.Uint16(b[UnitOffMorale:]))
	u.CritFlag = b[UnitOffCritFlag]
	u.CritCount = int16(binary.LittleEndian.Uint16(b[UnitOffCritCount:]))
	u.CritKills = int16(binary.LittleEndian.Uint16(b[UnitOffCritKills:]))
	u.InvincibilityTimer = int32(binary.LittleEndian.Uint32(b[UnitOffInvincibilityTimer:]))
	u.ClimbIdleTimestamp = binary.LittleEndian.Uint32(b[UnitOffClimbIdleTimestamp:])
	u.ActionID = int16(binary.LittleEndian.Uint16(b[UnitOffActionID:]))
	u.AIAttackChance = int16(binary.LittleEndian.Uint16(b[UnitOffAIAttackChance:]))
}

// SyncToRaw writes all known typed fields into u.Raw without altering any
// unknown or stale-pointer bytes in the shadow.
func (u *Unit) SyncToRaw() {
	b := u.Raw[:]
	binary.LittleEndian.PutUint16(b[UnitOffRecno:], uint16(u.Recno))
	binary.LittleEndian.PutUint16(b[UnitOffNationID:], uint16(u.NationID))
	binary.LittleEndian.PutUint32(b[UnitOffPosX:], math.Float32bits(u.X))
	binary.LittleEndian.PutUint32(b[UnitOffPosY:], math.Float32bits(u.Y))
	binary.LittleEndian.PutUint32(b[UnitOffPosZ:], math.Float32bits(u.Z))
	binary.LittleEndian.PutUint32(b[UnitOffAnimPhase:], math.Float32bits(u.AnimPhase))
	binary.LittleEndian.PutUint32(b[UnitOffHeading:], math.Float32bits(u.Heading))
	binary.LittleEndian.PutUint16(b[UnitOffAIType:], uint16(u.AIType))
	binary.LittleEndian.PutUint32(b[UnitOffTimestamp0:], u.Timestamps[0])
	binary.LittleEndian.PutUint32(b[UnitOffTimestamp1:], u.Timestamps[1])
	binary.LittleEndian.PutUint32(b[UnitOffTimestamp2:], u.Timestamps[2])
	binary.LittleEndian.PutUint32(b[UnitOffTimestamp3:], u.Timestamps[3])
	binary.LittleEndian.PutUint32(b[UnitOffStateFlag:], uint32(u.StateFlag))
	binary.LittleEndian.PutUint32(b[UnitOffXP:], uint32(u.XP))
	binary.LittleEndian.PutUint32(b[UnitOffHP:], uint32(u.HP))
	binary.LittleEndian.PutUint32(b[UnitOffMaxHP:], uint32(u.MaxHP))
	binary.LittleEndian.PutUint32(b[UnitOffBaseMaxHP:], uint32(u.BaseMaxHP))
	binary.LittleEndian.PutUint32(b[UnitOffEnergy:], uint32(u.Energy))
	binary.LittleEndian.PutUint32(b[UnitOffMaxEnergy:], uint32(u.MaxEnergy))
	binary.LittleEndian.PutUint16(b[UnitOffDefense:], uint16(u.Defense))
	binary.LittleEndian.PutUint16(b[UnitOffLeadership:], uint16(u.Leadership))
	binary.LittleEndian.PutUint16(b[UnitOffArmorLevel:], uint16(u.ArmorLevel))
	binary.LittleEndian.PutUint16(b[UnitOffMorale:], uint16(u.Morale))
	b[UnitOffCritFlag] = u.CritFlag
	binary.LittleEndian.PutUint16(b[UnitOffCritCount:], uint16(u.CritCount))
	binary.LittleEndian.PutUint16(b[UnitOffCritKills:], uint16(u.CritKills))
	binary.LittleEndian.PutUint32(b[UnitOffInvincibilityTimer:], uint32(u.InvincibilityTimer))
	binary.LittleEndian.PutUint32(b[UnitOffClimbIdleTimestamp:], u.ClimbIdleTimestamp)
	binary.LittleEndian.PutUint16(b[UnitOffActionID:], uint16(u.ActionID))
	binary.LittleEndian.PutUint16(b[UnitOffAIAttackChance:], uint16(u.AIAttackChance))

	// Ensure pointer-as-flag fields stay consistent for freshly synthesized units
	// without clobbering preserved retail non-zero pointers.
	if u.Sub33 != nil && binary.LittleEndian.Uint32(b[UnitOffSub33Ptr:]) == 0 {
		binary.LittleEndian.PutUint32(b[UnitOffSub33Ptr:], 1)
	}
	if u.Equipment != nil && binary.LittleEndian.Uint32(b[UnitOffEquipmentPtr:]) == 0 {
		binary.LittleEndian.PutUint32(b[UnitOffEquipmentPtr:], 1)
	}
	if u.Extra2A1 != nil && binary.LittleEndian.Uint32(b[UnitOffExtra2A1Ptr:]) == 0 {
		binary.LittleEndian.PutUint32(b[UnitOffExtra2A1Ptr:], 1)
	}
	if u.Tail335 != nil && binary.LittleEndian.Uint32(b[UnitOffTail335Ptr:]) == 0 {
		binary.LittleEndian.PutUint32(b[UnitOffTail335Ptr:], 1)
	}
}

// UnitType combines a unit.res definition with its STD.SET action and upgrade
// tables plus the per-type KLongs count used by section 13 (S12 §3.5).
type UnitType struct {
	ID       int // 1-based type ID (unit_code_to_id)
	Code     string
	Def      resources.UnitDef
	Actions  []resources.ActionRow
	Upgrades []resources.UpgradeRow
	KLongs   int // per-type entry count at type table +0x1AD (0 for all shipped units)
}

// UnitTypeTable indexes all loaded UnitTypes by 1-based ID and code.
type UnitTypeTable struct {
	Types  []UnitType
	byCode map[string]int
}

// BuildUnitTypeTable joins unit.res definitions with STD.SET action/upgrade tables.
func BuildUnitTypeTable(units *resources.UnitCatalogue, std *resources.STDSet) *UnitTypeTable {
	t := &UnitTypeTable{
		byCode: make(map[string]int),
	}
	if units == nil {
		return t
	}
	t.Types = make([]UnitType, 0, len(units.Units))
	for i, def := range units.Units {
		ut := UnitType{
			ID:   i + 1,
			Code: def.Code,
			Def:  def,
		}
		if std != nil {
			actKey := def.ActionTable
			if actKey == "" {
				actKey = def.Code
			}
			if rows, ok := std.ActionTableByCode(actKey); ok {
				ut.Actions = rows
			}
			if ups, ok := std.UpgradeTableByCode(def.Code); ok {
				ut.Upgrades = ups
			}
		}
		t.byCode[strings.ToUpper(ut.Code)] = len(t.Types)
		t.Types = append(t.Types, ut)
	}
	return t
}

// ByCode looks up a UnitType by code (case-insensitive).
func (t *UnitTypeTable) ByCode(code string) (UnitType, bool) {
	idx, ok := t.byCode[strings.ToUpper(code)]
	if !ok {
		return UnitType{}, false
	}
	return t.Types[idx], true
}

// ByID looks up a UnitType by 1-based ID.
func (t *UnitTypeTable) ByID(id int) (UnitType, bool) {
	if id < 1 || id > len(t.Types) {
		return UnitType{}, false
	}
	return t.Types[id-1], true
}

// CanProcessInCutScene reports the +0x2E flag (set by the script built-ins
// 0x4A, propagated to the unit's team). The CART AI skips thinking when it is
// 0 and the global cut-scene flag is set [h3 §6].
func (u *Unit) CanProcessInCutScene() bool { return u.Raw[UnitOffFlag2E] != 0 }

// SetCanProcessInCutScene writes the +0x2E flag.
func (u *Unit) SetCanProcessInCutScene(v bool) {
	if v {
		u.Raw[UnitOffFlag2E] = 1
	} else {
		u.Raw[UnitOffFlag2E] = 0
	}
}
