package script

// Mission result states (battle+0x308 / DAT_00A59298).
const (
	ResultRunning = 0
	ResultWon     = 1
	ResultLost    = 2
)

// End-condition record types (byte +0x00, set_end_condition_type) as the
// per-frame driver 0x471620 reads them:
//
//	0 primary goal: must be WIN for the mission to be won; its reward is paid on WIN
//	1 fail condition: LOSE on an enabled record loses the mission
//	2 bonus goal: reward paid on WIN; turns LOSE when the mission is won without it
//	3 forced-on goal: set to WIN when the mission is won
const (
	EndPrimary = 0
	EndFail    = 1
	EndBonus   = 2
	EndForced  = 3
)

// UpdateEndConditions is the end-condition half of the per-frame driver
// 0x471620, run after the script step. now is the battle clock (0xA500BA).
// awardXP is called once per paid record with its experience reward (the
// original grants it to the player's party through 0x5229A0; nil = skip).
//
// The original evaluates only while the result is 0 and records exist:
//  1. each record with a description, type 0 or 2, finish WIN and its reward
//     unpaid is paid once (gold to the mission purse 0xA596C4, XP to the party);
//  2. the mission is "won" unless an enabled, described type-0 record is not WIN;
//  3. an enabled, described type-1 record at LOSE sets result 2 and cancels the win;
//  4. the win holds from WinSince; once DelayBeforeWin ms passed and no cut scene
//     runs, result becomes 1, enabled type-3 records turn WIN, enabled described
//     type-2 records still NORMAL turn LOSE, and the mission-win sequence
//     (0x6E7900, "Yow win!") starts once.
func (w *WorldState) UpdateEndConditions(now int64, awardXP func(xp int)) {
	if w.Result == ResultRunning && w.EndCount != 0 {
		recs := w.EndCond[:w.EndCount]
		won := true
		for i := range recs {
			e := &recs[i]
			if e.DescSet && (e.Type == EndBonus || e.Type == EndPrimary) && e.Finish == 1 && !e.Paid {
				e.Paid = true
				if e.GoldAward != 0 {
					w.Gold += e.GoldAward
					w.GoldPaid += e.GoldAward
				}
				if e.ExpAward != 0 {
					w.XPPaid += e.ExpAward
					if awardXP != nil {
						awardXP(e.ExpAward)
					}
				}
			}
		}
		for i := range recs {
			if e := &recs[i]; e.Enabled != 0 && e.DescSet && e.Type == EndPrimary && e.Finish != 1 {
				won = false
				break
			}
		}
		for i := range recs {
			if e := &recs[i]; e.Enabled != 0 && e.DescSet && e.Type == EndFail && e.Finish == 2 {
				w.Result = ResultLost
				won = false
			}
		}
		switch {
		case !won:
			w.WinSince = 0
		case w.WinSince == 0:
			w.WinSince = now
		}
	}
	w.resolve(now)
	if w.Result == ResultRunning && w.WinSince != 0 &&
		uint32(now-w.WinSince) >= uint32(w.DelayBeforeWin) && !w.Cut.Active {
		w.Result = ResultWon
		for i := 0; i < w.EndCount; i++ {
			if e := &w.EndCond[i]; e.Enabled != 0 && e.Type == EndForced {
				e.Finish = 1
			}
		}
		for i := 0; i < w.EndCount; i++ {
			if e := &w.EndCond[i]; e.Enabled != 0 && e.DescSet && e.Type == EndBonus && e.Finish == 0 {
				e.Finish = 2
			}
		}
		if !w.MissionOver {
			w.MissionOver = true
			w.event(now, "MISSION_WIN", "Yow win!")
		}
	}
}

// tickTimeLimit counts the mission time limit down (0x4CD5D0): at or below
// zero the mission is lost. Called with each tick's delta while running.
func (w *WorldState) tickTimeLimit(dt int) {
	if w.Result != ResultRunning || w.GameTimeLimit[0] <= 0 {
		return
	}
	if w.GameTimeLimit[1] > 0 {
		w.GameTimeLimit[1] -= dt
	}
	if w.GameTimeLimit[1] < 1 {
		w.Result = ResultLost
	}
}
