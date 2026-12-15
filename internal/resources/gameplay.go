package resources

import (
	"fmt"
	"strings"

	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// DifficultyMultipliers stores the 4 difficulty tiers (0=Easy, 1=Normal,
// 2=Hard, 3=VeryHard) for _D (hostile attack), _A (AI combat parameter), and
// _B (AI block chance).
//
// Parity note (S09 §1): the original loader reads *_A a second time instead of
// *_B, so in parity mode (fixQuirks == false) Block equals AI. With
// fixQuirks == true, Block reads the actual *_B keys from {GAME}.
type DifficultyMultipliers struct {
	Damage [4]float32 // EASY_D, NORM_D, DIFF_D, VDIFF_D
	AI     [4]float32 // EASY_A, NORM_A, DIFF_A, VDIFF_A
	Block  [4]float32 // parity: copies AI; fixQuirks: EASY_B, NORM_B, DIFF_B, VDIFF_B
}

// ProjectileParams holds the {THROWI} parameters for one projectile family
// (ARW, PROJ, EXPL, STM, STC, CAN; S07 §4.1, loader 0x5525B0). TL, DL, MXD,
// MND and TR are parsed with atoi; MXD/MND/TR are converted to float when
// copied into the record (0x498E90) [C i33 1].
type ProjectileParams struct {
	TL  int     // lifetime (ms): removed when launch + TL < clock (0x4913C0)
	DL  int     // max travel distance (world units, planar) of the sweep 0x4913C0
	M   float32 // mass
	MXD float32 // max range (atoi)
	MND float32 // min range (atoi)
	FC  float32 // launch force
	TR  float32 // impact/blast radius, event value of 0x514C40 (atoi)
	AV  float32 // average launch speed (units/s)
	GL  float32 // gravity multiplier (0 = straight flight)
	ZE  float32 // look-ahead height of the projectile object test (0x693750), not a launch offset
}

// LightningParams are the nine LG_* keys of {WEFFECTS} (i39 2.5, i40 5.3):
// shipped values 1500, 800, 200, 250, 300, 150, 100, 0.6, 2.0.
type LightningParams struct {
	MinDist  int     // LG_MND: bolt distance in front of the eye
	Range    int     // LG_R: distance spread and sideways offset bound
	MinH     int     // LG_MNH: bolt height above the focus
	MaxH     int     // LG_MXH
	Life     int     // LG_T: bolt life (ms, scaled by s)
	Flash    int     // LG_LT: gamma flash length (ms, scaled by s)
	Interval int     // LG_ITV: gap between bolts of a burst (ms, scaled)
	Var      float32 // LG_V: s = randf(1 - V/2, 1 + V/2)
	Gamma    float32 // LG_G: flash gamma
}

// GameplayConfig holds the typed effective constants loaded from
// Resource\GAMEPLAY.RES using the exact per-key atoi/atof semantics documented
// in S09 §1, doc 03, and S07 §4.1.
type GameplayConfig struct {
	FixQuirks bool

	// Truncated-to-int in parity mode (S09 §1):
	//   STR_DAM "3.0" -> 3 (int16)
	//   DEX_DAM "1.5" -> 1 (int16) in parity; 1.5 with FixQuirks
	//   DEF_RAT "0.3" -> 0 (int16) in parity; 0.3 with FixQuirks
	// Stored as float32 so combat formulas can read one typed field cleanly
	// while carrying exact truncated values (3.0, 1.0, 0.0) in parity mode.
	StrDam float32
	DexDam float32
	DefRat float32

	// Attribute-to-stat short integers (atoi -> int16, S09 §1)
	HPPer  int16
	EPPer  int16
	StrPer int16
	DefPer int16
	DexPer int16
	LdsPer int16

	// Documented atof -> float32 keys (S09 §1)
	AIMove   float32 // AI_MOVE (1.2)
	CritExp  float32 // CRITEXP (3.0)
	MorChU   float32 // MOR_CH_U (1.0)
	MorChT   float32 // MOR_CH_T (0.3)
	AmrExDef float32 // AMREXDEF (0.5)
	SieUDam  float32 // SIE_UDAM (1.5)
	IdleCC   float32 // IDLE_CC (0.01)
	Idle2Ch  float32 // IDLE2_CH (0.2): idle variant IDLE2 threshold (0x429EC0)
	Idle3Ch  float32 // IDLE3_CH (0.4): absolute threshold for IDLE3
	InDanger float32 // INDANGER (0.2)
	MemExp   float32 // MEM_EXP (0.4)
	LdExp    float32 // LD_EXP (0.4)
	DistP    float32 // DIST_P (0.5)
	DefFall  float32 // DEF_FALL (0.2)
	DefHPR   float32 // DEF_HP_R (0.1)

	// Movement / aiming float32 constants (doc 03 §7-8)
	TurnAng float32 // TURN_ANG (6.0)
	AimR    float32 // AIM_R (25.0)
	AimMxD  float32 // AIM_MXD (2500.0)
	AimHA   float32 // AIM_HA (60.0)
	ClSpd   float32 // CL_SPD (0.01)

	// Integer combat/movement/economy constants (atoi -> int, S09 §1, doc 03)
	BodyR    int // BODY_R (32)
	ReachDt  int // REACH_DT (15)
	LdFmDt   int // LD_FM_DT (160000)
	WkDist   int // WK_DIST (50)
	HorseWD  int // HORSE_WD (500)
	InitWC   int // INIT_W_C (5)
	MaxWC    int // MAX_W_C (30)
	JumpMaxD int // JUMPMAXD (100)
	// PeffR is PEFF_R (0xA3CCC8, read as int16): the water-wake emission
	// spacing factor of 0x501190 (7 shipped) [C: i71 Q3d].
	PeffR    int16
	JumpMinD int // JUMPMIND (100)
	ClbIdle  int // CLB_IDLE (20)
	MinDexS  int // MINDEXS (30)
	MaxDexS  int // MAXDEXS (200)
	ChainPro int // CHAINPRO (200)

	EgAtkMP  int // EGATK_MP (40)
	EgAtkHP  int // EGATK_HP (20; dead in original)
	HAtkMP   int // HATK_MP (6; dead in original)
	RecovMP  int // RECOV_MP (1)
	RecovT   int // RECOV_T (10000)
	RecovHP  int // RECOV_HP (10000)
	BlockPer int // BLOCKPER (50)
	BlockAng int // BLOCKANG (70)
	TFallF   int // T_FALLF (6000)
	VFallF   int // V_FALLF (3000)
	FFallR   int // F_FALLR (250)
	ArrFall  int // ARR_FALL (25)
	FellDur  int // FELL_DUR (2500)
	InvcDur  int // INVC_DUR (6000)
	CriDiff  int // CRI_DIFF (10)
	CriTime  int // CRI_TIME (10000)
	FAttack  int // F_ATTACK (130)
	FDefend  int // F_DEFEND (70)
	WpDamg   int // WP_DAMG (0)
	AmrDef   int // AMR_DEF (1)
	MorNor   int // MOR_NOR (50)
	FallS    int // FALL_S (800)
	FallE    int // FALL_E (2400)
	ArrAccu  int // ARR_ACCU (50)
	ArwAth   int // ARW_ATH (10)
	ArwTime  int // ARW_TIME (30000)
	MaxCom   int // MAX_COM (2000)
	LevelArr int // LEVELARR (5000): ms a unit keeps its level-up arrow flag +0x130 (0x52C490)
	LevStep  int // LEVSTEP (300): ms per frame of the HUD level-up arrow (0x704260)
	ComLim   int // COM_LIM (200; dead)
	ComTime  int // COM_TIME (1000; dead)
	ComCons  int // COM_CONS (1; dead)
	EPNor    int // EP_NOR (6)
	EPCap    int // EP_CAP (15)
	EPGen    int // EP_GEN (30)
	CBonusL  int // C_BONUSL (50)
	EBonusL  int // E_BONUSL (100)
	MBonusL  int // M_BONUSL (3)

	// Drop-item chances in percent by unit class 1..6 (index 0 unused), rolled
	// at spawn by 0x4F8550: DropInf for ranking < 3 (LINF HINF POLE MACE ARC
	// CRO _DI), DropCap for captains (LCAP HCAP PCAP MCAP ACAP CCAP _DI).
	DropInf, DropCap [7]int

	// Lightning is the {WEFFECTS} section (loader 0x547140, i40 5.3).
	Lightning LightningParams

	Difficulty  DifficultyMultipliers
	Projectiles map[string]ProjectileParams // keyed by ARW, PROJ, EXPL, STM, STC, CAN

	// Raw maps uppercased key -> raw value string across all payloads, and
	// Payloads retains the parsed GameplayDoc per RES13 entry (ECON, THROWI, ...).
	Raw      map[string]string
	Payloads map[string]*text.GameplayDoc
}

// LoadGameplay reads and parses Resource\GAMEPLAY.RES from fsys.
// Pass fixQuirks = false for strict parity (S09 §1).
func LoadGameplay(fsys *vfs.FS, fixQuirks bool) (*GameplayConfig, error) {
	b, err := fsys.ReadFile("Resource/GAMEPLAY.RES")
	if err != nil {
		return nil, fmt.Errorf("resources: read GAMEPLAY.RES: %w", err)
	}
	return ParseGameplay(b, fixQuirks)
}

// ParseGameplay decodes a raw GAMEPLAY.RES RES13 container into GameplayConfig.
func ParseGameplay(b []byte, fixQuirks bool) (*GameplayConfig, error) {
	c, err := res.Parse(b, res.RES13)
	if err != nil {
		return nil, fmt.Errorf("resources: parse GAMEPLAY.RES container: %w", err)
	}

	g := &GameplayConfig{
		FixQuirks:   fixQuirks,
		Projectiles: make(map[string]ProjectileParams),
		Raw:         make(map[string]string),
		Payloads:    make(map[string]*text.GameplayDoc, len(c.Entries)),
	}

	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: GAMEPLAY.RES/%s payload: %w", e.Name, err)
		}
		doc, err := text.ParseGameplay(pl)
		if err != nil {
			return nil, fmt.Errorf("resources: GAMEPLAY.RES/%s text: %w", e.Name, err)
		}
		name := strings.ToUpper(e.Name)
		g.Payloads[name] = doc
		for _, entry := range doc.Entries {
			g.Raw[strings.ToUpper(entry.Key)] = entry.Value
		}
	}

	g.applyTypedValues()
	return g, nil
}

func (g *GameplayConfig) raw(key string) string {
	return g.Raw[strings.ToUpper(key)]
}

func (g *GameplayConfig) atoi(key string) int {
	return cAtoi(g.raw(key))
}

func (g *GameplayConfig) atof32(key string) float32 {
	return cAtof32(g.raw(key))
}

func (g *GameplayConfig) applyTypedValues() {
	// S09 §1: STR_DAM, DEX_DAM, DEF_RAT are read with atoi in the retail binary!
	g.StrDam = float32(int16(g.atoi("STR_DAM")))
	if g.FixQuirks {
		g.DexDam = g.atof32("DEX_DAM")
		g.DefRat = g.atof32("DEF_RAT")
	} else {
		g.DexDam = float32(int16(g.atoi("DEX_DAM")))
		g.DefRat = float32(int16(g.atoi("DEF_RAT")))
	}

	g.HPPer = int16(g.atoi("HP_PER"))
	g.EPPer = int16(g.atoi("EP_PER"))
	g.StrPer = int16(g.atoi("STR_PER"))
	g.DefPer = int16(g.atoi("DEF_PER"))
	g.DexPer = int16(g.atoi("DEX_PER"))
	g.LdsPer = int16(g.atoi("LDS_PER"))

	// Documented atof -> float32 keys (S09 §1).
	g.AIMove = g.atof32("AI_MOVE")
	g.CritExp = g.atof32("CRITEXP")
	g.MorChU = g.atof32("MOR_CH_U")
	g.MorChT = g.atof32("MOR_CH_T")
	g.AmrExDef = g.atof32("AMREXDEF")
	g.SieUDam = g.atof32("SIE_UDAM")
	g.IdleCC = g.atof32("IDLE_CC")
	g.Idle2Ch = g.atof32("IDLE2_CH")
	g.Idle3Ch = g.atof32("IDLE3_CH")
	g.InDanger = g.atof32("INDANGER")
	g.MemExp = g.atof32("MEM_EXP")
	g.LdExp = g.atof32("LD_EXP")
	g.DistP = g.atof32("DIST_P")
	g.DefFall = g.atof32("DEF_FALL")
	g.DefHPR = g.atof32("DEF_HP_R")

	g.TurnAng = g.atof32("TURN_ANG")
	g.AimR = g.atof32("AIM_R")
	g.AimMxD = g.atof32("AIM_MXD")
	g.AimHA = g.atof32("AIM_HA")
	g.ClSpd = g.atof32("CL_SPD")
	g.Lightning = LightningParams{
		MinDist: g.atoi("LG_MND"), Range: g.atoi("LG_R"), MinH: g.atoi("LG_MNH"), MaxH: g.atoi("LG_MXH"),
		Life: g.atoi("LG_T"), Flash: g.atoi("LG_LT"), Interval: g.atoi("LG_ITV"),
		Var: g.atof32("LG_V"), Gamma: g.atof32("LG_G"),
	}

	// Documented atoi -> int keys.
	g.BodyR = g.atoi("BODY_R")
	g.ReachDt = g.atoi("REACH_DT")
	g.LdFmDt = g.atoi("LD_FM_DT")
	g.WkDist = g.atoi("WK_DIST")
	g.HorseWD = g.atoi("HORSE_WD")
	g.InitWC = g.atoi("INIT_W_C")
	g.MaxWC = g.atoi("MAX_W_C")
	g.JumpMaxD = g.atoi("JUMPMAXD")
	g.PeffR = int16(g.atoi("PEFF_R"))
	g.JumpMinD = g.atoi("JUMPMIND")
	g.ClbIdle = g.atoi("CLB_IDLE")
	g.MinDexS = g.atoi("MINDEXS")
	g.MaxDexS = g.atoi("MAXDEXS")
	g.ChainPro = g.atoi("CHAINPRO")

	g.EgAtkMP = g.atoi("EGATK_MP")
	g.EgAtkHP = g.atoi("EGATK_HP")
	g.HAtkMP = g.atoi("HATK_MP")
	g.RecovMP = g.atoi("RECOV_MP")
	g.RecovT = g.atoi("RECOV_T")
	g.RecovHP = g.atoi("RECOV_HP")
	g.BlockPer = g.atoi("BLOCKPER")
	g.BlockAng = g.atoi("BLOCKANG")
	g.TFallF = g.atoi("T_FALLF")
	g.VFallF = g.atoi("V_FALLF")
	g.FFallR = g.atoi("F_FALLR")
	g.ArrFall = g.atoi("ARR_FALL")
	g.FellDur = g.atoi("FELL_DUR")
	g.InvcDur = g.atoi("INVC_DUR")
	g.CriDiff = g.atoi("CRI_DIFF")
	g.CriTime = g.atoi("CRI_TIME")
	g.FAttack = g.atoi("F_ATTACK")
	g.FDefend = g.atoi("F_DEFEND")
	g.WpDamg = g.atoi("WP_DAMG")
	g.AmrDef = g.atoi("AMR_DEF")
	g.MorNor = g.atoi("MOR_NOR")
	g.FallS = g.atoi("FALL_S")
	g.FallE = g.atoi("FALL_E")
	g.ArrAccu = g.atoi("ARR_ACCU")
	g.ArwAth = g.atoi("ARW_ATH")
	g.ArwTime = g.atoi("ARW_TIME")
	g.MaxCom = g.atoi("MAX_COM")
	g.LevelArr = g.atoi("LEVELARR")
	g.LevStep = g.atoi("LEVSTEP")
	g.ComLim = g.atoi("COM_LIM")
	g.ComTime = g.atoi("COM_TIME")
	g.ComCons = g.atoi("COM_CONS")
	g.EPNor = g.atoi("EP_NOR")
	g.EPCap = g.atoi("EP_CAP")
	g.EPGen = g.atoi("EP_GEN")
	g.CBonusL = g.atoi("C_BONUSL")
	g.EBonusL = g.atoi("E_BONUSL")
	g.MBonusL = g.atoi("M_BONUSL")
	for i, k := range [6]string{"LINF", "HINF", "POLE", "MACE", "ARC", "CRO"} {
		g.DropInf[i+1] = g.atoi(k + "_DI")
	}
	for i, k := range [6]string{"LCAP", "HCAP", "PCAP", "MCAP", "ACAP", "CCAP"} {
		g.DropCap[i+1] = g.atoi(k + "_DI")
	}

	// Difficulty multipliers (S09 §1):
	// EASY/NORM/DIFF/VDIFF x _D, _A, _B (retail re-reads _A for _B!).
	tiers := [4]string{"EASY", "NORM", "DIFF", "VDIFF"}
	for i, pfx := range tiers {
		g.Difficulty.Damage[i] = g.atof32(pfx + "_D")
		g.Difficulty.AI[i] = g.atof32(pfx + "_A")
		if g.FixQuirks {
			g.Difficulty.Block[i] = g.atof32(pfx + "_B")
		} else {
			g.Difficulty.Block[i] = g.atof32(pfx + "_A")
		}
	}

	// Projectile families in {THROWI} (S07 §4.1).
	for _, fam := range []string{"ARW", "PROJ", "EXPL", "STM", "STC", "CAN"} {
		// Keys may be stored either as "<FAM>_<FIELD>" or inside a section named <FAM>.
		if p, ok := g.parseProjectileFamily(fam); ok {
			g.Projectiles[fam] = p
		}
	}
}

func (g *GameplayConfig) parseProjectileFamily(fam string) (ProjectileParams, bool) {
	// Check prefixed keys first (e.g. ARW_TL, CAN_FC), then section-scoped keys inside THROWI.
	var p ProjectileParams
	found := false
	get := func(field string) (string, bool) {
		if v, ok := g.Raw[fam+"_"+field]; ok {
			return v, true
		}
		if doc, ok := g.Payloads["THROWI"]; ok {
			if e, ok := doc.LookupInSection(fam, field); ok {
				return e.Value, true
			}
		}
		return "", false
	}

	if v, ok := get("TL"); ok {
		p.TL = cAtoi(v)
		found = true
	}
	if v, ok := get("DL"); ok {
		p.DL = cAtoi(v)
		found = true
	}
	if v, ok := get("M"); ok {
		p.M = cAtof32(v)
		found = true
	}
	if v, ok := get("MXD"); ok {
		p.MXD = float32(cAtoi(v))
		found = true
	}
	if v, ok := get("MND"); ok {
		p.MND = float32(cAtoi(v))
		found = true
	}
	if v, ok := get("FC"); ok {
		p.FC = cAtof32(v)
		found = true
	}
	if v, ok := get("TR"); ok {
		p.TR = float32(cAtoi(v))
		found = true
	}
	if v, ok := get("AV"); ok {
		p.AV = cAtof32(v)
		found = true
	}
	if v, ok := get("GL"); ok {
		p.GL = cAtof32(v)
		found = true
	}
	if v, ok := get("ZE"); ok {
		p.ZE = cAtof32(v)
		found = true
	}
	return p, found
}
