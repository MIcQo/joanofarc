package engine

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

// i71 Q3b: a ranking > 3 death drops (here: tries and fails, no stage) every
// MISSION entry of both containers, removes every entry of that type, keeps
// the others, and records the unit copy (0x4CDA10).
func TestRankingDeathDropsMissionItems(t *testing.T) {
	cb, _, v := synthetic(t)
	cb.ps.mp.script = &missionScript{unitsHost: &unitsHost{ents: cb.ps.mp.ents}, changes: map[int32]bool{}}
	cb.items = &resources.ItemCatalogue{Items: []resources.ItemDef{
		{Code: "LETTER", ItemClass: "MISSION"}, {Code: "SWORD", ItemClass: "WEAPON"},
	}}
	vr := cb.record(v)
	binary.LittleEndian.PutUint32(vr.Raw[entities.UnitOffTier:], 4)
	eq := entities.NewHeroEquipment()
	put := func(c *entities.Container, id int) {
		var rec [entities.ContainerItemRecSize]byte
		encodeEntry(rec[:], ui.InvEntry{ID: id, Count: 1, Level: 1})
		c.Items.Add(rec)
	}
	put(eq.Containers[1], 1)
	put(eq.Containers[1], 2)
	put(eq.Containers[1], 1)
	put(eq.Containers[2], 1)
	put(eq.Containers[0], 1) // the belt (+0x12) is not walked
	vr.Equipment = eq
	cb.missionDrop(v, vr)
	ids := func(c *entities.Container) (out []int) {
		c.Items.ForEachLive(func(_ int32, r *[entities.ContainerItemRecSize]byte) { out = append(out, decodeEntry(r[:]).ID) })
		return
	}
	if got := ids(eq.Containers[1]); len(got) != 1 || got[0] != 2 {
		t.Fatalf("bag %v, want only the sword", got)
	}
	if got := ids(eq.Containers[2]); len(got) != 0 {
		t.Fatalf("troop %v, want empty", got)
	}
	if got := ids(eq.Containers[0]); len(got) != 1 {
		t.Fatalf("belt %v, want untouched", got)
	}
	if n := len(cb.ps.mp.script.deadHeroes); n != 1 {
		t.Fatalf("dead copies %d, want 1", n)
	}
	// Ranking 3: nothing.
	put(eq.Containers[1], 1)
	binary.LittleEndian.PutUint32(vr.Raw[entities.UnitOffTier:], 3)
	cb.missionDrop(v, vr)
	if got := ids(eq.Containers[1]); len(got) != 2 || len(cb.ps.mp.script.deadHeroes) != 1 {
		t.Fatalf("ranking 3 dropped: %v", got)
	}
}

// i71 Q3a: a dying siege weapon of the French nation queues SMS 15 with its
// Name; a CANNON switches to model variant 1 whatever its nation (+0x3C5).
func TestSiegeDeathWreckAndFrenchSMS(t *testing.T) {
	for _, c := range []struct {
		nation  int16
		special string
		sms     bool
		variant int
	}{
		{2, "CANNON", true, 1}, {1, "CANNON", false, 1}, {2, "SEIGE_TOWER", true, 0}, {1, "BATTERING_RAM", false, 1},
	} {
		cb, _, v := synthetic(t)
		cb.ps.mp.script = &missionScript{unitsHost: &unitsHost{ents: cb.ps.mp.ents}, changes: map[int32]bool{}}
		v.class, v.special, v.name, v.nation = 8, c.special, "Cannon", c.nation
		cb.record(v).NationID = c.nation
		cb.onDeath(v, nil)
		ws := cb.ps.mp.script.State()
		got := len(ws.Notices) == 1 && ws.Notices[0].Row == ui.SMSDestroyed && ws.Notices[0].Arg == "Cannon"
		if got != c.sms {
			t.Fatalf("%+v: notices %+v", c, ws.Notices)
		}
		if n := rdI32(cb.record(v).Raw[:], unitOffModelVariant); n != c.variant {
			t.Fatalf("%+v: variant %d", c, n)
		}
	}
}

// i71 Q3d: the wake emits on entering a box, then every PEFF_R * WalkSpeed
// of travel (RunSpeed while running), on 0x1A / 0x18 starts, never in an
// idle-family action, and only while the unit is strictly below the water z.
func TestWaterWakeSpacing(t *testing.T) {
	cb, _, v := synthetic(t)
	cb.peffR = 7
	v.act.unit.WalkSpeed, v.act.unit.RunSpeed = 3, 5
	regs := []resources.WaterRegion{{X: 0, Y: 0, Z: 10, Width: 2000, Length: 2000, Particles: []string{"watersplash", "splash2"}}}
	step := func(x float32, act int) int {
		n := cb.WakeEmits
		v.act.pos = [3]float32{x, 0, 0}
		v.action = act
		cb.waterWake(v, regs)
		return cb.WakeEmits - n
	}
	if step(0, 0x0A) != 1 { // entering: one script (the last entry is the splash)
		t.Fatal("no wake on entering the water")
	}
	if step(20, 0x0A) != 0 || step(21, 0x0A) != 1 { // 7 * 3 = 21
		t.Fatal("walk spacing not 21")
	}
	if step(55, 0x0B) != 0 || step(56, 0x0B) != 1 { // 7 * 5 = 35
		t.Fatal("run spacing not 35")
	}
	if step(57, 0x1A) != 1 || step(58, 0x1A) != 0 {
		t.Fatal("0x1A emits once at its start")
	}
	if step(200, 1) != 0 { // idle family: no test at all
		t.Fatal("idle unit made a wake")
	}
	v.act.pos[2] = 10 // at the water z: not below
	v.action = 0x0A
	cb.waterWake(v, regs)
	if cb.wakes[v.rec].box != 0 {
		t.Fatal("box id kept out of the water")
	}
}

// i71 Q1: a structure without a .pro shape is a sphere of its model; the
// arrow is a sphere of radius 10; the contact is the swept-sphere one and
// independent of the step length (2 ms vs 33 ms sampling of the flight).
func TestArrowHitsStructureSphere(t *testing.T) {
	run := func(steps int) (float32, bool) {
		cb, _, _ := synthetic(t)
		s := structure.New(1, &structure.Proto{Class: structure.ClassObstacle, HP: 100, NeedCollision: true}, [3]float32{200, 0, 0}, 0, 0)
		s.Scale = 1.5
		s.HitShape = physics.Shape{Kind: physics.ShapeSphere, Center: [3]float32{0, 0, 20}, Radius: 20}
		cb.structs = structure.NewSet()
		cb.structs.Add(s)
		sh := &shot{hitR: 10}
		y := float32(39) // 30 * 1.5 ... radius 20 * 1.5 = 30, plus the arrow's 10
		for i := 0; i < steps; i++ {
			a := [3]float32{400 * float32(i) / float32(steps), y, 30}
			b := [3]float32{400 * float32(i+1) / float32(steps), y, 30}
			if t, ok := cb.structProjectileHit(s, sh, a, b); ok {
				return a[0] + (b[0]-a[0])*t, true
			}
		}
		return 0, false
	}
	x1, ok1 := run(4)
	x2, ok2 := run(66)
	if !ok1 || !ok2 || x1-x2 > 0.01 || x2-x1 > 0.01 {
		t.Fatalf("contacts %v %v / %v %v", x1, ok1, x2, ok2)
	}
	cb, _, _ := synthetic(t)
	s := structure.New(1, &structure.Proto{Class: structure.ClassObstacle, NeedCollision: true}, [3]float32{200, 0, 0}, 0, 0)
	s.HitShape = physics.Shape{Kind: physics.ShapeSphere, Center: [3]float32{0, 0, 20}, Radius: 20}
	if _, ok := cb.structProjectileHit(s, &shot{hitR: 10}, [3]float32{0, 31, 20}, [3]float32{400, 31, 20}); ok {
		t.Fatal("hit beyond r 20 + 10")
	}
	if _, ok := cb.structProjectileHit(s, &shot{hitR: 10}, [3]float32{0, 29, 20}, [3]float32{400, 29, 20}); !ok {
		t.Fatal("missed within r 20 + 10")
	}
	if _, ok := cb.structProjectileHit(s, &shot{hitR: 10}, [3]float32{-1500, 29, 20}, [3]float32{400, 29, 20}); ok {
		t.Fatal("hit from beyond the 1000 prefilter")
	}
	s.CollisionOff = true
	if _, ok := cb.structProjectileHit(s, &shot{hitR: 10}, [3]float32{0, 0, 20}, [3]float32{400, 0, 20}); ok {
		t.Fatal("hit with collision kind 0")
	}
	// No NeedCollision: 0x4227C0 builds no body (0x6AF310 null), so 0x68DE40
	// never tests the item.
	s.CollisionOff = false
	s.Proto.NeedCollision = false
	if _, ok := cb.structProjectileHit(s, &shot{hitR: 10}, [3]float32{0, 0, 20}, [3]float32{400, 0, 20}); ok {
		t.Fatal("hit a structure without a physics body")
	}
}

// 0x68DE40 item body filter: projectile kinds are skipped; kind 0x14 (a
// WALL body) only against moving kinds 0 / 1, never against a projectile.
func TestItemBodyPasses(t *testing.T) {
	for _, k := range []int{2, 3, 4, 5, 0x12} {
		if itemBodyPasses(k, 2) {
			t.Fatalf("item body kind %#x passed", k)
		}
	}
	if !itemBodyPasses(0, 0) || !itemBodyPasses(0, 2) {
		t.Fatal("kind 0 item rejected")
	}
	if itemBodyPasses(0x14, 0) || itemBodyPasses(0x14, 1) {
		t.Fatal("kind 0x14 passed against kind 0 / 1")
	}
	for _, f := range physics.FamilyNames {
		if !itemBodyPasses(0x14, physics.BodyType[f]) {
			t.Fatalf("wall body skipped against %s", f)
		}
	}
	w := structure.New(1, &structure.Proto{Class: structure.ClassWall, NeedCollision: true}, [3]float32{}, 0, 0)
	if k, ok := structBody(w); !ok || k != itemBodyKindWall {
		t.Fatalf("wall body %#x %v", k, ok)
	}
	o := structure.New(2, &structure.Proto{Class: structure.ClassObstacle}, [3]float32{}, 0, 0)
	if _, ok := structBody(o); ok {
		t.Fatal("body without NeedCollision")
	}
}

// 0x68DE40 order: the first structure hit in list order wins, not the
// nearest; a unit hit in the same step wins over any structure.
func TestShotHitOrderUnitsFirst(t *testing.T) {
	sphere := physics.Shape{Kind: physics.ShapeSphere, Center: [3]float32{0, 0, 30}, Radius: 5}
	mk := func(rec int, x float32) *structure.Structure {
		s := structure.New(rec, &structure.Proto{Class: structure.ClassObstacle, NeedCollision: true}, [3]float32{x, 0, 0}, 0, 0)
		s.HitShape = sphere
		return s
	}
	cb, _, _ := synthetic(t)
	far, near := mk(1, 300), mk(2, 100)
	cb.structs = structure.NewSet()
	cb.structs.Add(far)
	cb.structs.Add(near)
	got, _ := cb.structFirstHit(&shot{hitR: 10}, [3]float32{0, 0, 30}, [3]float32{400, 0, 30})
	if got != far {
		t.Fatalf("first hit %v, want recno 1 (list order)", got)
	}

	// v's arrow flies -x from 70 through a structure at 60 and unit a at 50.
	_, cb, a, v := projRig(t)
	cb.structs = structure.NewSet()
	cb.structs.Add(mk(1, 60))
	fly := &shot{pr: &physics.Projectile{Pos: [3]float32{70, 0, 30}, Velocity: [3]float32{-30, 0, 0}}, shooter: v.rec, hitR: 10}
	cb.addShot(fly)
	cb.stepShots(33)
	if !fly.dead || cb.ArrowHits != 1 {
		t.Fatalf("unit not hit first: dead %v arrow hits %d", fly.dead, cb.ArrowHits)
	}
	// Without the unit the same step stops on the structure.
	_, cb, a, v = projRig(t)
	cb.order = []int{cb.hero, v.rec}
	delete(cb.units, a.rec)
	cb.structs = structure.NewSet()
	cb.structs.Add(mk(1, 60))
	fly = &shot{pr: &physics.Projectile{Pos: [3]float32{70, 0, 30}, Velocity: [3]float32{-30, 0, 0}}, shooter: v.rec, hitR: 10}
	cb.addShot(fly)
	cb.stepShots(33)
	if !fly.dead || cb.ArrowHits != 0 {
		t.Fatalf("structure not hit: dead %v arrow hits %d", fly.dead, cb.ArrowHits)
	}
}

// i71 Q1: the .pro CollisionType wins over the default sphere; a rigid model's
// default sphere is the vertex-box midpoint and the largest vertex distance.
func TestStructFirstShowShapeAndRigidSphere(t *testing.T) {
	box := physics.Shape{Kind: physics.ShapeBox, Min: [3]float32{-1, -1, 0}, Max: [3]float32{1, 1, 2}}
	s := structure.New(1, &structure.Proto{Shape: box, HasShape: true}, [3]float32{}, 0, 0)
	if got := structFirstShowShape(nil, s); got != box {
		t.Fatalf("pro shape %+v", got)
	}
	s = structure.New(1, &structure.Proto{Shape: physics.Shape{Kind: physics.ShapeNone}, HasShape: true}, [3]float32{}, 0, 0)
	if got := structFirstShowShape(nil, s); got.Kind != physics.ShapeNone {
		t.Fatalf("no model, CollisionType None: %+v", got)
	}
	smo := &resources.SMO{Objects: []resources.SMOObject{
		{Vertices: []resources.SMOVertex{{Position: [3]float32{0, 0, 0}}, {Position: [3]float32{4, 0, 0}}}},
		{Vertices: []resources.SMOVertex{{Position: [3]float32{4, 2, 0}}}},
	}}
	c, r := rigidSphere(smo)
	if c != [3]float32{2, 1, 0} || r < 2.236 || r > 2.237 {
		t.Fatalf("sphere %v %v", c, r)
	}
}

// i71 Q1: arrows are radius-10 spheres; without an ammo item the CAN family
// has no model sphere here.
func TestShotSphereByFamily(t *testing.T) {
	cb, a, _ := synthetic(t)
	if _, r := cb.shotSphere(a, physics.FamARW); r != 10 {
		t.Fatalf("arrow r %v", r)
	}
	if _, r := cb.shotSphere(nil, physics.FamCAN); r != 0 {
		t.Fatalf("cannon r %v", r)
	}
	cb.items = &resources.ItemCatalogue{Items: []resources.ItemDef{{Code: "BOLT", ItemType: "Normal Bolt"}}}
	a.act.unit.Raw = map[string]string{"srangeweaponid": "BOLT"}
	if _, r := cb.shotSphere(a, physics.FamCAN); r != 10 {
		t.Fatalf("bolt item r %v", r)
	}
}

// i71 Q3a / 0x511060: the variant swap keeps the pose, restarts the current
// action on the new table (else IDLE) and the shipped CANNON variant 1 is the
// BROKEN_CANNON wreck with its own action table.
func TestModelVariantSwap(t *testing.T) {
	mk := func(moves ...string) *animation.Character {
		set := &animation.ActionSet{}
		for i, m := range moves {
			set.Actions = append(set.Actions, &animation.Action{Row: resources.ActionRow{Position: "STAND", Movement: m},
				HasClip: true, Clip: animation.Clip{Name: m, StartMs: float32(i * 100), EndMs: float32(i*100 + 100)}})
		}
		return &animation.Character{Rig: animation.NewRig(nil, 1), Actions: set}
	}
	old := mk("IDLE", "RUN")
	a := &missionActor{char: old, anim: animation.NewAnimator(old.Rig), pos: [3]float32{5, 6, 7}, heading: 30}
	run, _ := old.Actions.Find(animation.ActionKey{Movement: "RUN"})
	a.anim.Play(run.Library, run.Clip, animation.PlayOptions{Loop: true})
	nw := mk("IDLE", "RUN")
	if !a.setModelVariant(&unitAssets{char: nw}) || a.char != nw || a.pos != [3]float32{5, 6, 7} || a.heading != 30 {
		t.Fatal("swap did not keep the pose")
	}
	if _, c, _ := a.anim.Clip(); c.Name != "RUN" || !a.anim.Looping() {
		t.Fatalf("restarted %q", c.Name)
	}
	if a.setModelVariant(&unitAssets{char: nw}) {
		t.Fatal("same variant rebuilt")
	}
	idleOnly := mk("IDLE")
	a.setModelVariant(&unitAssets{char: idleOnly})
	if _, c, _ := a.anim.Clip(); c.Name != "IDLE" {
		t.Fatalf("missing action did not fall back to IDLE: %q", c.Name)
	}
	fs := dataFS(t)
	units, err := resources.LoadUnits(fs)
	if err != nil {
		t.Skip(err)
	}
	def, ok := units.ByCode("CANNON")
	if !ok || len(def.ModelLevels) < 1 || !strings.EqualFold(def.ModelLevels[0].Animation, "BROKEN_CANNON") {
		t.Fatalf("CANNON levels %+v", def.ModelLevels)
	}
	std, err := resources.LoadSTDSet(fs)
	if err != nil {
		t.Skip(err)
	}
	if _, ok := std.ActionTableByCode(def.ModelLevels[0].Animation); !ok {
		t.Fatal("no BROKEN_CANNON action table")
	}
}

// dq 0x507FC0: families 3-5 fly the unit type's SRangeWeaponId item (type
// +0x177), not the equipment ammo; the shipped siege items are not ammo
// types, so their sphere is the level-2 model's geometry sphere.
func TestRealSiegeShotSphere(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Skip(err)
	}
	us, err := resources.LoadUnits(fsys)
	if err != nil {
		t.Fatal(err)
	}
	its, err := resources.LoadItems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	cb, a, _ := synthetic(t)
	cb.vf, cb.items = fsys, its
	for _, c := range []struct {
		unit string
		fam  int
	}{{"CANNON", physics.FamCAN}, {"TREBUCHET", physics.FamSTC}} {
		u, ok := us.ByCode(c.unit)
		if !ok {
			t.Fatalf("no %s", c.unit)
		}
		a.act.unit = u
		it, ok := its.ByCode(u.Raw["srangeweaponid"])
		if !ok {
			t.Fatalf("%s names no item", c.unit)
		}
		_, want, _ := modelBoundSphere(fsys, shotFlightModel(it))
		if _, r := cb.shotSphere(a, c.fam); r != want || r <= 0 || r == pickupAmmoR {
			t.Fatalf("%s sphere r %v, want the %s model's %v", c.unit, r, it.Code, want)
		}
	}
}
