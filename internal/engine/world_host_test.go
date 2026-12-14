package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	fscript "joanofarc/internal/format/script"
	gscript "joanofarc/internal/gameplay/script"
)

// stubUnits is a minimal unit layer for running scripts without the world:
// every code resolves to a stable, valid recno.
type stubUnits struct {
	*WorldHost
	next  int
	codes map[string]int
}

func (h *stubUnits) alloc(code string) int {
	if u, ok := h.codes[code]; ok {
		return u
	}
	h.next++
	h.codes[code] = h.next
	return h.next
}
func (h *stubUnits) LoadUnit(code, nation string) int { return 0 }
func (h *stubUnits) AddUnit(code, nation string) int  { return h.alloc("add:" + code) }
func (h *stubUnits) SearchUnitByCode(code string) int { return h.alloc(code) }
func (h *stubUnits) SearchForUnit(u int, f string, r int) int {
	return h.alloc(fmt.Sprintf("s%d%s", u, f))
}

func openCI(root string) fscript.Opener {
	return func(p string) ([]byte, error) {
		dir := root
		for _, part := range strings.Split(p, "/") {
			ents, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			found := ""
			for _, e := range ents {
				if strings.EqualFold(e.Name(), part) {
					found = e.Name()
				}
			}
			if found == "" {
				return nil, os.ErrNotExist
			}
			dir = filepath.Join(dir, found)
		}
		return os.ReadFile(dir)
	}
}

// runScript runs one scenario for ticks battle ticks of 33 ms and returns a
// digest of the call trace, the world state and the scenario state.
func runScript(t *testing.T, root, name string, ticks int) (digest string, distinct int, st *gscript.WorldState) {
	sc, err := gscript.Load(gscript.ScenarioPath(name), openCI(root))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	h := &stubUnits{WorldHost: &WorldHost{}, codes: map[string]int{}}
	called := map[string]bool{}
	hash := sha256.New()
	vm := gscript.New(sc, gscript.Config{Host: h, Seed: 1, Trace: func(n string, a []gscript.Value) {
		called[n] = true
		fmt.Fprintln(hash, n, a)
	}})
	for i := 0; i < ticks; i++ {
		h.Advance(33)
		vm.Tick()
		if vm.Err != nil {
			t.Fatalf("%s tick %d: %v", name, i, vm.Err)
		}
	}
	fmt.Fprintf(hash, "%s %+v %d", h.State().Digest(), *vm.State(), vm.Ticks)
	return hex.EncodeToString(hash.Sum(nil)[:8]), len(called), h.State()
}

// Every shipped scenario script runs 600 ticks against the stub engine host
// without error, makes progress, and replays to an identical digest.
func TestShippedScenariosRunDeterministically(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(root, "script", "scenario", "*.sce"))
	if len(files) != 35 {
		t.Fatalf("%d scenario scripts, want 35", len(files))
	}
	sort.Strings(files)
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		d1, n, st := runScript(t, root, name, 600)
		d2, _, _ := runScript(t, root, name, 600)
		if d1 != d2 {
			t.Errorf("%s: digest differs between runs: %s vs %s", name, d1, d2)
		}
		if n == 0 {
			t.Errorf("%s: no built-in was called", name)
		}
		if want, ok := map[string]int{"S1L1_des": 7, "S3L1_des": 13, "S5L1_des": 37}[name]; ok && st.EndCount != want {
			t.Errorf("%s: %d end conditions, want %d (progress check)", name, st.EndCount, want)
		}
		t.Logf("%-28s %3d built-ins, end conds %d, dialogs open %d, digest %s", name, n, st.EndCount, len(st.Dialogs), d1)
	}
}
