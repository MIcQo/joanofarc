package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/resources"

	"joanofarc/internal/input"
	"joanofarc/internal/rules"
)

// settle runs a few ticks so the hero stands on the ground.
func settle(ps *playSession) {
	for i := 0; i < 5; i++ {
		ps.tick(33)
	}
}

func TestHeroEnergyAttackPaysEPAndHP(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	h := ps.heroCU()
	h.maxE, h.ep, h.maxH, h.hp = 100, 100, 100, 100
	wantEP, wantHP := rules.EnergyAttackCost(ps.cb.cc, 100, 100, 100)
	// JOAN's ENGATK row is 'N': no energy attack before ENERGY_ATTACK_UP is
	// taken (0x500D40(0x1E) / 0x50D4B0).
	if ps.heroEnergyAttack() || h.ep != 100 {
		t.Fatal("energy attack without the skill")
	}
	grantSkill(t, ps, "ENERGY_ATTACK_UP")
	if !ps.heroEnergyAttack() {
		t.Fatal("energy attack refused")
	}
	if h.ep != 100-wantEP || h.hp != 100-wantHP || h.action != 0x1E || h.epStamp != ps.cb.clock {
		t.Fatalf("ep %d hp %d action %#x (cost %d/%d)", h.ep, h.hp, h.action, wantEP, wantHP)
	}
	// Not enough EP: refused and nothing is spent.
	ps2 := bootPlayTest(t, BootOptions{})
	settle(ps2)
	grantSkill(t, ps2, "ENERGY_ATTACK_UP")
	h2 := ps2.heroCU()
	h2.maxE, h2.ep = 100, wantEP-1
	if ps2.heroEnergyAttack() || h2.ep != wantEP-1 {
		t.Fatal("energy attack without EP")
	}
	// HP must stay strictly above the HP cost.
	h2.ep, h2.maxH, h2.hp = 100, 100, wantHP
	if ps2.heroEnergyAttack() {
		t.Fatal("HP == cost must fail (strict)")
	}
}

func TestHeroRushAndDownAndHeavyCosts(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	h := ps.heroCU()
	h.maxE, h.ep = 100, 3 // row ENERGY_PT is 5
	if ps.heroRush(true) {
		t.Fatal("rush without EP")
	}
	h.ep = 50
	// RUSH row 'N' and RUSH_ATTACK (level 3) not taken: the skill-gated block
	// refuses, so only the light-key block (no skill gate) rushes.
	if ps.heroRush(false) || h.ep != 50 {
		t.Fatal("heavy-key rush without RUSH_ATTACK")
	}
	if !ps.heroRush(true) || h.ep != 45 || h.action != 0x53 {
		t.Fatalf("rush: ep %d action %#x", h.ep, h.action)
	}
	ps2 := bootPlayTest(t, BootOptions{})
	settle(ps2)
	h2 := ps2.heroCU()
	if !ps2.heroDownAttack() || h2.action != 0x22 {
		t.Fatalf("down attack: action %#x", h2.action)
	}
}

// The bow: toggle, draw (0x30), ready (0x36), shoot (0x33) with one ammo
// spent; the draw time shortens with RATE_OF_FIRE only through the enhancer.
func TestHeroBowFlowAndAmmo(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	h := ps.heroCU()
	h.ranged = 10
	ps.mp.script.Side().Set(ammoKey(ps.recno), 3)
	var f input.Frame
	f.Pressed[input.ActRangeToggle] = true
	ps.heroBow(&f, false)
	if ps.bow.phase != bowLoad {
		t.Fatalf("phase %d", ps.bow.phase)
	}
	f = input.Frame{}
	for i := 0; i < 200 && ps.bow.phase == bowLoad; i++ {
		ps.hero.anim.Advance(33)
		ps.cb.clock += 33 // the draw time runs on the sim clock (0x42AD50)
		ps.heroBow(&f, false)
	}
	if ps.bow.phase != bowReady {
		t.Fatalf("never ready: %d", ps.bow.phase)
	}
	before := ps.cb.Shots
	ps.heroBow(&f, true)
	if ps.cb.Shots != before+1 || ps.bow.phase != bowShoot {
		t.Fatalf("shots %d phase %d", ps.cb.Shots, ps.bow.phase)
	}
	if got := ps.mp.script.Side().Get(ammoKey(ps.recno)); got != 2 {
		t.Fatalf("ammo %d", got)
	}
	f.Pressed[input.ActRangeToggle] = true
	ps.heroBow(&f, false)
	if ps.bow.phase != bowOff {
		t.Fatal("toggle again leaves")
	}
}

func TestGameOverIdlesWorldOnce(t *testing.T) {
	t.Parallel()
	ps := bootPlayTest(t, BootOptions{})
	settle(ps)
	ps.gameOver()
	if !ps.over || ps.cb.heroSwing() != nil {
		t.Fatal("game over state")
	}
	ps.gameOver() // a second call is a no-op (+0x9EC)
}

// grantSkill appends a taken UPITEM skill to the hero's skill table.
func grantSkill(t *testing.T, ps *playSession, code string) {
	t.Helper()
	uh := ps.mp.script.unitsHost
	if uh.std == nil {
		uh.std, _ = resources.LoadSTDSet(uh.fsys)
	}
	for i, r := range uh.std.UpItem {
		if strings.EqualFold(strings.TrimSpace(r.Code), code) {
			st := uh.skillsOf(int(ps.recno))
			st.Entries = append(st.Entries, entities.SkillEntry{Item: i + 1, Slots: 1, Taken: 1, Learned: 1})
			uh.putSkills(int(ps.recno), st)
			return
		}
	}
	t.Fatalf("no UPITEM %s", code)
}
