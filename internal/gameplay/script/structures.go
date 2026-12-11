package script

import "joanofarc/internal/gameplay/structure"

// StructureHost is implemented by hosts that run the destructible structures
// (gate, obstacle, house, wall, box and keg objects of the stage). The gate
// and wall built-ins read and write the structure itself when the item recno
// names one, so damage, the level steps and the scripts share one HP.
type StructureHost interface {
	Structure(item int) *structure.Structure
	StructureByName(name string) *structure.Structure
}

// structOf returns the structure behind an item recno, nil when the host runs
// none or the recno is not a structure.
func structOf(hosts ...any) func(i int) *structure.Structure {
	return func(i int) *structure.Structure {
		if i == 0 {
			return nil
		}
		for _, h := range hosts {
			if sh, ok := h.(StructureHost); ok {
				if s := sh.Structure(i); s != nil {
					return s
				}
			}
		}
		return nil
	}
}

// structGate is the gate/wall object field access of the gate built-ins on a
// structure: the gate getters need class 1, the wall ones class 4 (the casts
// vtbl+0x4C / +0x58 return no object for other classes); setters change
// nothing on other classes and never run a level step or the fire test.
func structGate(s *structure.Structure, kind, key string, bad int, set bool, v int) Value {
	want := structure.ClassGate
	if kind == "wall" {
		want = structure.ClassWall
	}
	if s.Proto.Class != want {
		if set {
			return Int(0)
		}
		return Int(bad)
	}
	if set {
		switch key {
		case "hp":
			s.HP = int32(v)
		case "maxhp":
			s.MaxHP = int32(v)
		}
		return Int(0)
	}
	switch key {
	case "state":
		return Int(int(s.State))
	case "hp":
		return Int(int(s.HP))
	case "maxhp":
		return Int(int(s.MaxHP))
	case "attacked":
		return Bool(s.Attacked)
	}
	return Int(bad)
}
