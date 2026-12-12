package script

// GarrisonHost is the optional host extension that receives the facility
// garrison set-up of the barrack built-ins (docs/ghidra/i31 4.2):
// facility_barrack_add_leader is 0x6548F0 -> 0x467DD0 (leader type +0x7B,
// group +0x7F, level +0x7D and the two names; ignored once a leader type is
// set) and facility_barrack_add_member is 0x654960 -> 0x467EA0 (one queue
// entry of type, count and level; group +0x7F). The engine's facility runtime
// spawns the units (engine/facility_play.go). Hosts without it keep only the
// side state the built-ins already record.
type GarrisonHost interface {
	GarrisonLeader(fac, typ, group, level int, name, short string)
	GarrisonMember(fac, typ, group, n, level int)
	GarrisonOrder(fac, id, prio int, p [4]int, timeout int)
	GarrisonFollow(fac, rec int)
}

// SetupGarrisonUnit is the team part of the garrison spawner 0x467590 for a
// freshly created unit u (docs/ghidra/i31 4.2): the group id goes to +0x31;
// a leader (ranking > 2, the 0x5089E0 rule) gets its team struct (0x447600)
// and takes every existing unit with the same group (0x438F80); a member
// joins leader's team (0x51FE60 -> 0x438F80) when leader is non-zero.
func SetupGarrisonUnit(h UnitHost, u, group, leader int) {
	r := unitRec(h, u)
	if r == nil {
		return
	}
	r.s16(uTeam, group)
	if leader != 0 && leader != u {
		joinTeam(h, u, r, leader)
		h.Touch(TabUnit, u)
		return
	}
	if r.i32(uTier) > 2 {
		makeLeader(h, u, r)
		for m := h.Slots(TabUnit); m >= 1; m-- { // 0x467590 walks the units from the top
			if m == u {
				continue
			}
			// 0x4216D0 == 0: not a leader and no valid leader of its own.
			if mr := unitRec(h, m); mr != nil && mr.i16(uTeam) == group && !mr.isLeader() &&
				(mr.i16(uLeader) == 0 || unitRec(h, mr.i16(uLeader)) == nil) {
				joinTeam(h, m, mr, u)
				h.Touch(TabUnit, m)
			}
		}
	}
	h.Touch(TabUnit, u)
}
