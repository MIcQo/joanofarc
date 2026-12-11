package script

import (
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
		// (unit, filter, range, fromLeader, place, angle1, angle2), i4 section 7.
		if !c.Host.UnitValid(a.Int(0)) {
			return Int(0), nil
		}
		if sh, ok := c.Host.(SearchHost); ok {
			return Int(sh.SearchForUnitEx(a.Int(0), a.Str(1), a.Int(2), a.Int(3), a.Int(4), a.Int(5), a.Int(6))), nil
		}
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
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(0), nil
		}
		c.Host.SetUnitPos(u, a.Float(1), a.Float(2), a.Float(3))
		return Int(u), nil // returns the recno (0x6554F0)
	})
	r.reg("set_unit_dir", func(c *Ctx, a Args) (Value, error) {
		if !c.Host.UnitValid(a.Int(0)) {
			return Int(0), nil
		}
		c.Host.SetUnitDir(a.Int(0), a.Float(1))
		return Int(1), nil // 0x655590
	})
	r.reg("get_unit_dir", func(c *Ctx, a Args) (Value, error) {
		// ftol(unit+0x1A): the heading in radians truncated (0..6), 0x655680.
		if !c.Host.UnitValid(a.Int(0)) {
			return Int(0), nil
		}
		return Int(int(c.Host.UnitDir(a.Int(0)))), nil
	})
	r.reg("random_number", func(c *Ctx, a Args) (Value, error) { // 0..n-1 (0x590540)
		if c.VM.cfg.Rand != nil {
			return Int(c.VM.cfg.Rand(a.Int(0))), nil
		}
		return Int(c.VM.rng.Rand(a.Int(0))), nil
	})

	// Stage, mode and flag access (scenario state).
	r.reg("get_scenario_stage", func(c *Ctx, a Args) (Value, error) { return Int(c.State().Stage), nil })
	r.reg("set_scenario_stage", func(c *Ctx, a Args) (Value, error) {
		c.State().Stage = a.Int(0)
		return Int(1), nil
	})
	r.reg("set_scenario_mode", func(c *Ctx, a Args) (Value, error) {
		c.State().Mode = scenarioMode(a.Str(0))
		return Int(0), nil
	})
	// Flag banks (i3 §2): 32-bit dwords, 1-based index (idx-1)&31, the
	// setter ORs in (v&0xFF)<<b over the cleared bit and returns 1.
	flagPair := func(get, set string, bank func(*Scenario) *uint32) {
		r.reg(get, func(c *Ctx, a Args) (Value, error) {
			return Int(int(*bank(c.State()) >> uint((a.Int(0)-1)&31) & 1)), nil
		})
		r.reg(set, func(c *Ctx, a Args) (Value, error) {
			b := uint((a.Int(0) - 1) & 31)
			p := bank(c.State())
			*p = *p&^(1<<b) | uint32(a.Int(1)&0xFF)<<b
			return Int(1), nil
		})
	}
	flagPair("get_scenario_bit_flag", "set_scenario_bit_flag", func(s *Scenario) *uint32 { return &s.Flags })
	flagPair("get_scenario_event_bit_flag", "set_scenario_event_bit_flag", func(s *Scenario) *uint32 { return &s.Event[0] })
	flagPair("get_scenario_event_bit_flag_2", "set_scenario_event_bit_flag_2", func(s *Scenario) *uint32 { return &s.Event[1] })
	flagPair("get_scenario_event_bit_flag_3", "set_scenario_event_bit_flag_3", func(s *Scenario) *uint32 { return &s.Event[2] })
	r.reg("reset_scenario_event_bit_flag", func(c *Ctx, a Args) (Value, error) {
		c.State().Event[0] = 0 // event bank 1 only
		return Int(1), nil
	})
	r.reg("backup_bit_flag", func(c *Ctx, a Args) (Value, error) { // 0x65AB90: all four dwords
		s := c.State()
		s.FlagBackup = [4]uint32{s.Flags, s.Event[0], s.Event[1], s.Event[2]}
		return Int(1), nil
	})
	r.reg("restore_bit_flag", func(c *Ctx, a Args) (Value, error) { // 0x65ACA0
		s := c.State()
		s.Flags, s.Event[0], s.Event[1], s.Event[2] = s.FlagBackup[0], s.FlagBackup[1], s.FlagBackup[2], s.FlagBackup[3]
		return Int(1), nil
	})

	// pause_script: one global deadline on the battle clock (0x65C4A0).
	r.reg("pause_script", func(c *Ctx, a Args) (Value, error) {
		c.VM.pauseDeadline = c.Host.Clock() + int64(a.Int(0))
		return Int(1), nil
	})

	// WAIT predicates for the 11 blocking FUNC ids and give_order (i3 §3).
	p := Predicates{
		0x12D: func(c *Ctx, a Args) bool { return c.Host.CutsceneCameraDone() },
		0x130: func(c *Ctx, a Args) bool { return !c.Host.BuyOpen() },
		0x149: func(c *Ctx, a Args) bool { return !c.Host.TitleBusy() },
		0x14A: func(c *Ctx, a Args) bool { return c.VM.pauseDeadline < c.Host.Clock() }, // strict
		0x181: func(c *Ctx, a Args) bool { return !c.Host.BriefOpen() },
		0x18E: func(c *Ctx, a Args) bool { return !c.Host.LetterOpen() },
		0x186: func(c *Ctx, a Args) bool { return !c.Host.CutsceneActive() && !c.Host.CutsceneBusy() },
		0x12F: func(c *Ctx, a Args) bool { return !c.Host.CutsceneBusy() || c.Host.CutState() == 7 },
		fscript.IDGiveOrder: func(c *Ctx, a Args) bool {
			u, id := a.Int(0), c.Call.NameID
			if !c.Host.UnitValid(u) {
				return true
			}
			// Cutscene skip shortcut (0x661CA0): the order is force-completed.
			if cs := c.Host.CutState(); cs == 0 || (cs >= 6 && cs <= 8 && !c.Host.CutAux()) {
				if c.Host.OrderSkip(u, id) {
					return true
				}
			}
			return c.Host.OrderDone(u, id)
		},
	}
	cut := func(c *Ctx, a Args) bool { // 0x65AF50
		cs := c.Host.CutState()
		return cs == 0 || cs == 2 || c.Host.CutSkip()
	}
	p[0x128], p[0x129], p[0x12E] = cut, cut, cut
	registerUnits(r)    // builtins_units.go
	registerWorld(r, p) // builtins_world.go
	registerM8b(r)      // builtins_m8b.go
	return r, p
}
