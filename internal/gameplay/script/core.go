package script

import (
	"fmt"

	"joanofarc/internal/ai"
	fscript "joanofarc/internal/format/script"
)

// reg registers a built-in by its table name.
func (r Registry) reg(name string, f Func) {
	b, ok := fscript.Lookup(name)
	if !ok {
		panic("script: unknown built-in " + name)
	}
	r[b.ID] = f
}

func bitOK(i int) bool { return i >= 0 && i < 64 }

// scenarioModes is the set_scenario_mode string table (0x4CD790); unknown
// strings select BATTLE (3).
func scenarioMode(s string) int {
	switch s {
	case "SCENARIO_NORMAL_MODE":
		return 0
	case "SCENARIO_INTERACT_MODE":
		return 1
	case "SCENARIO_TRAINING_MODE":
		return 2
	}
	return 3
}

// Core returns the core built-ins (roadmap M8a) and the WAIT predicates that
// belong to them. Every other id of the 407-entry table is "unimplemented":
// it logs once and returns 0 of the right ResultType.
func Core() (Registry, Predicates) {
	r := Registry{}
	// Queries and unit settings shared with the native AI.
	r.reg("search_for_unit", func(c *Ctx, a Args) (Value, error) {
		return Int(c.Host.SearchForUnit(a.Int(0), a.Str(1), a.Int(2))), nil
	})
	r.reg("search_unit_by_code", func(c *Ctx, a Args) (Value, error) {
		return Int(c.Host.SearchUnitByCode(a.Str(0))), nil
	})
	r.reg("set_unit_mode", func(c *Ctx, a Args) (Value, error) {
		c.Host.SetUnitMode(a.Int(0), ai.Mode(a.Int(1)))
		return Int(0), nil
	})
	r.reg("set_unit_attack_behaviour", func(c *Ctx, a Args) (Value, error) {
		c.Host.SetUnitAttackBehaviour(a.Int(0), a.Str(1))
		return Int(0), nil
	})
	r.reg("get_unit_range", func(c *Ctx, a Args) (Value, error) {
		return Int(c.Host.UnitRange(a.Int(0), a.Int(1))), nil
	})
	r.reg("get_curr_task_para", func(c *Ctx, a Args) (Value, error) {
		return Int(c.Host.CurrTaskPara(a.Int(0), a.Int(1))), nil
	})

	// Tasks and orders: arg 1 = unit recno, arg 2 = name (resolved at parse
	// time into Call.NameID), then the parameters.
	task := func(team bool) Func {
		return func(c *Ctx, a Args) (Value, error) {
			var p [5]int
			for i := range p {
				p[i] = a.Int(2 + i)
			}
			c.Host.GiveTask(a.Int(0), c.Call.NameID, p, team)
			return Int(0), nil
		}
	}
	r.reg("give_task", task(false))
	r.reg("give_team_task", task(true))
	r.reg("stop_curr_task", func(c *Ctx, a Args) (Value, error) {
		c.Host.StopCurrTask(a.Int(0))
		return Int(0), nil
	})
	r.reg("give_order", func(c *Ctx, a Args) (Value, error) {
		var p [7]int
		for i := range p {
			p[i] = a.Int(2 + i)
		}
		c.Host.GiveOrder(a.Int(0), c.Call.NameID, p)
		return Int(0), nil
	})
	r.reg("stop_all_order", func(c *Ctx, a Args) (Value, error) {
		c.Host.StopAllOrder(a.Int(0))
		return Int(0), nil
	})

	// Spawn and placement.
	r.reg("load_unit", func(c *Ctx, a Args) (Value, error) {
		return Int(c.Host.LoadUnit(a.Str(0), a.Str(1))), nil
	})
	r.reg("add_unit", func(c *Ctx, a Args) (Value, error) {
		return Int(c.Host.AddUnit(a.Str(0), a.Str(1))), nil
	})
	r.reg("set_unit_pos", func(c *Ctx, a Args) (Value, error) {
		c.Host.SetUnitPos(a.Int(0), a.Float(1), a.Float(2), a.Float(3))
		return Int(0), nil
	})
	r.reg("set_unit_dir", func(c *Ctx, a Args) (Value, error) {
		c.Host.SetUnitDir(a.Int(0), a.Float(1))
		return Int(0), nil
	})
	r.reg("get_unit_dir", func(c *Ctx, a Args) (Value, error) {
		return Int(int(c.Host.UnitDir(a.Int(0)))), nil
	})
	r.reg("random_number", func(c *Ctx, a Args) (Value, error) { // [H] 0..n-1
		if n := a.Int(0); n > 0 {
			return Int(c.Host.Rand(n)), nil
		}
		return Int(0), nil
	})

	// Stage, mode and flag access (scenario state).
	r.reg("get_scenario_stage", func(c *Ctx, a Args) (Value, error) { return Int(c.State().Stage), nil })
	r.reg("set_scenario_stage", func(c *Ctx, a Args) (Value, error) {
		c.State().Stage = a.Int(0)
		return Int(0), nil
	})
	r.reg("set_scenario_mode", func(c *Ctx, a Args) (Value, error) {
		c.State().Mode = scenarioMode(a.Str(0))
		return Int(0), nil
	})
	flagPair := func(get, set string, bank func(*Scenario) *uint64) {
		r.reg(get, func(c *Ctx, a Args) (Value, error) {
			i := a.Int(0)
			return Bool(bitOK(i) && *bank(c.State())&(1<<uint(i)) != 0), nil
		})
		r.reg(set, func(c *Ctx, a Args) (Value, error) {
			i := a.Int(0)
			if !bitOK(i) {
				return Int(0), fmt.Errorf("flag index %d out of range", i)
			}
			if a.Int(1) != 0 {
				*bank(c.State()) |= 1 << uint(i)
			} else {
				*bank(c.State()) &^= 1 << uint(i)
			}
			return Int(0), nil
		})
	}
	flagPair("get_scenario_bit_flag", "set_scenario_bit_flag", func(s *Scenario) *uint64 { return &s.Flags })
	flagPair("get_scenario_event_bit_flag", "set_scenario_event_bit_flag", func(s *Scenario) *uint64 { return &s.Event[0] })
	flagPair("get_scenario_event_bit_flag_2", "set_scenario_event_bit_flag_2", func(s *Scenario) *uint64 { return &s.Event[1] })
	flagPair("get_scenario_event_bit_flag_3", "set_scenario_event_bit_flag_3", func(s *Scenario) *uint64 { return &s.Event[2] })
	r.reg("reset_scenario_event_bit_flag", func(c *Ctx, a Args) (Value, error) {
		c.State().Event[0] = 0 // [H] resets the first event bank
		return Int(0), nil
	})
	r.reg("backup_bit_flag", func(c *Ctx, a Args) (Value, error) {
		c.State().FlagBackup = c.State().Flags // [H]
		return Int(0), nil
	})
	r.reg("restore_bit_flag", func(c *Ctx, a Args) (Value, error) {
		c.State().Flags = c.State().FlagBackup // [H]
		return Int(0), nil
	})

	// pause_script: one global deadline on the battle clock (0x65C4A0).
	r.reg("pause_script", func(c *Ctx, a Args) (Value, error) {
		c.VM.pauseDeadline = c.Host.Clock() + int64(a.Int(0))
		return Int(1), nil
	})

	p := Predicates{
		0x14A: func(c *Ctx, a Args) bool { return c.VM.pauseDeadline < c.Host.Clock() }, // strict
		fscript.IDGiveOrder: func(c *Ctx, a Args) bool {
			return c.Host.OrderDone(a.Int(0), c.Call.NameID)
		},
	}
	return r, p
}
