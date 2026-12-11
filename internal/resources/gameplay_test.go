package resources

import (
	"testing"

	"joanofarc/internal/format/res"
)

func buildSyntheticGameplayRES(t *testing.T) []byte {
	t.Helper()
	unitPayload := "" +
		"{UNIT}\r\n" +
		"[STR_DAM]3.0 // comment\r\n" +
		"[DEX_DAM]1.5\r\n" +
		"[DEF_RAT]0.3\r\n" +
		"[HP_PER]4\r\n" +
		"[EP_PER]3\r\n" +
		"[STR_PER]1\r\n" +
		"[DEF_PER]1\r\n" +
		"[DEX_PER]1\r\n" +
		"[LDS_PER]1\r\n" +
		"[AI_MOVE]1.2\r\n" +
		"[CRITEXP]3.0\r\n" +
		"[MOR_CH_U]1.0\r\n" +
		"[MOR_CH_T]0.3\r\n" +
		"[AMREXDEF]0.5\r\n" +
		"[SIE_UDAM]1.5\r\n" +
		"[IDLE_CC]0.01\r\n" +
		"[IDLE2_CH]0.2\r\n" +
		"[IDLE3_CH]0.4\r\n" +
		"[INDANGER]0.2\r\n" +
		"[MEM_EXP]0.4\r\n" +
		"[LD_EXP]0.4\r\n" +
		"[DIST_P]0.5\r\n" +
		"[DEF_FALL]0.2\r\n" +
		"[DEF_HP_R]0.1\r\n" +
		"[BODY_R]32\r\n" +
		"[BLOCKPER]50\r\n" +
		"[BLOCKANG]70\r\n" +
		"[F_ATTACK]130\r\n" +
		"[F_DEFEND]70\r\n" +
		"[INVC_DUR]6000\r\n" +
		"[EGATK_MP]40\r\n" +
		"[MAX_COM]2000\r\n"

	gamePayload := "" +
		"{GAME}\r\n" +
		"[EASY_D]0.7\r\n" +
		"[NORM_D]1.0\r\n" +
		"[DIFF_D]1.5\r\n" +
		"[VDIFF_D]2.0\r\n" +
		"[EASY_A]0.5\r\n" +
		"[NORM_A]1.0\r\n" +
		"[DIFF_A]1.5\r\n" +
		"[VDIFF_A]2.0\r\n" +
		"[EASY_B]0.25\r\n" +
		"[NORM_B]0.75\r\n" +
		"[DIFF_B]1.25\r\n" +
		"[VDIFF_B]1.75\r\n"

	throwiPayload := "" +
		"{CAN}\r\n" +
		"[TL]10000\r\n" +
		"[MXD]4000\r\n" +
		"[MND]500\r\n" +
		"[FC]120000\r\n" +
		"[TR]150\r\n" +
		"[AV]3000\r\n" +
		"[GL]1\r\n" +
		"[ZE]20\r\n"

	raw, err := res.Marshal(res.RES13, []res.RawEntry{
		{Name: "UNIT", Payload: []byte(unitPayload)},
		{Name: "GAME", Payload: []byte(gamePayload)},
		{Name: "THROWI", Payload: []byte(throwiPayload)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestGameplayEffectiveValuesS09 verifies the exact per-key atoi/atof typing
// and difficulty *_B quirk documented in S09 §1 (doc 08 M4 acceptance).
func TestGameplayEffectiveValuesS09(t *testing.T) {
	raw := buildSyntheticGameplayRES(t)

	// 1. Strict parity mode (fixQuirks = false)
	gp, err := ParseGameplay(raw, false)
	if err != nil {
		t.Fatalf("ParseGameplay(parity): %v", err)
	}
	if gp.StrDam != 3 {
		t.Errorf("STR_DAM = %v, want 3", gp.StrDam)
	}
	if gp.DexDam != 1 {
		t.Errorf("DEX_DAM (parity atoi) = %v, want 1", gp.DexDam)
	}
	if gp.DefRat != 0 {
		t.Errorf("DEF_RAT (parity atoi) = %v, want 0", gp.DefRat)
	}
	if gp.HPPer != 4 || gp.EPPer != 3 || gp.StrPer != 1 || gp.DefPer != 1 || gp.DexPer != 1 || gp.LdsPer != 1 {
		t.Errorf("*_PER mismatch: HP=%d EP=%d STR=%d DEF=%d DEX=%d LDS=%d",
			gp.HPPer, gp.EPPer, gp.StrPer, gp.DefPer, gp.DexPer, gp.LdsPer)
	}
	if gp.AIMove != float32(1.2) || gp.CritExp != float32(3.0) || gp.MorChT != float32(0.3) ||
		gp.AmrExDef != float32(0.5) || gp.SieUDam != float32(1.5) || gp.IdleCC != float32(0.01) || gp.Idle2Ch != float32(0.2) || gp.Idle3Ch != float32(0.4) ||
		gp.InDanger != float32(0.2) || gp.MemExp != float32(0.4) || gp.LdExp != float32(0.4) ||
		gp.DistP != float32(0.5) || gp.DefFall != float32(0.2) || gp.DefHPR != float32(0.1) {
		t.Errorf("atof float32 fields mismatch: %+v", gp)
	}
	if gp.BodyR != 32 || gp.BlockPer != 50 || gp.BlockAng != 70 || gp.FAttack != 130 || gp.FDefend != 70 || gp.InvcDur != 6000 {
		t.Errorf("int fields mismatch: BodyR=%d BlockPer=%d BlockAng=%d", gp.BodyR, gp.BlockPer, gp.BlockAng)
	}

	// Parity difficulty quirk: Block (_B) equals AI (_A), ignoring *_B in file!
	wantA := [4]float32{0.5, 1.0, 1.5, 2.0}
	wantD := [4]float32{0.7, 1.0, 1.5, 2.0}
	if gp.Difficulty.Damage != wantD {
		t.Errorf("Difficulty.Damage = %v, want %v", gp.Difficulty.Damage, wantD)
	}
	if gp.Difficulty.AI != wantA {
		t.Errorf("Difficulty.AI = %v, want %v", gp.Difficulty.AI, wantA)
	}
	if gp.Difficulty.Block != wantA {
		t.Errorf("Difficulty.Block (parity) = %v, want %v (same as _A per S09 §1)", gp.Difficulty.Block, wantA)
	}

	// Projectile family parsed.
	can, ok := gp.Projectiles["CAN"]
	if !ok || can.FC != 120000 || can.AV != 3000 || can.TR != 150 || can.GL != 1 {
		t.Errorf("CAN projectile = %+v (ok=%v)", can, ok)
	}

	// 2. FixOriginalQuirks mode (fixQuirks = true)
	gpFix, err := ParseGameplay(raw, true)
	if err != nil {
		t.Fatalf("ParseGameplay(fixQuirks): %v", err)
	}
	if gpFix.DexDam != float32(1.5) {
		t.Errorf("DEX_DAM (fixQuirks) = %v, want 1.5", gpFix.DexDam)
	}
	if gpFix.DefRat != float32(0.3) {
		t.Errorf("DEF_RAT (fixQuirks) = %v, want 0.3", gpFix.DefRat)
	}
	wantB := [4]float32{0.25, 0.75, 1.25, 1.75}
	if gpFix.Difficulty.Block != wantB {
		t.Errorf("Difficulty.Block (fixQuirks) = %v, want %v", gpFix.Difficulty.Block, wantB)
	}
}
