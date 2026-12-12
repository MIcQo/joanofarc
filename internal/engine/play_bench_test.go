package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"joanofarc/internal/platform"
)

// Headless mission-1 play benchmarks: the real mode 9 loop (mission script,
// native AI, HUD) stepped through Engine.StepFrame on the null render device,
// so both the world tick and the per-frame draw preparation are measured.
//
//	go test ./internal/engine -run '^$' -bench BenchmarkPlay -benchmem \
//	    -cpuprofile cpu.out -memprofile mem.out
//
// Every frame is one update and one render at 33 ms. The hero alternates
// between running and standing so movement, auto-target and the interact
// searches run too. BenchmarkPlayFrame also reports the p99 and the worst
// frame (stutter) of the timed frames.

func bootBenchPlay(b testing.TB) (*Engine, *platform.HeadlessWindow) {
	b.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		b.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(b.TempDir(), "joa.toml"),
		DataDir:    root, Headless: true, Width: 1024, Height: 768,
		SkipMovies: true, Mission: 1, Play: true, HUD: true,
		SimSeed: 1, CosmeticSeed: 2, Scheme: "K",
	})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(eng.Close)
	eng.Config.SaveDir = b.TempDir()
	win := eng.Window.(*platform.HeadlessWindow)
	for i := 0; i < 300; i++ { // mode switch, script init, first auto-save
		benchFrame(eng, win, i)
	}
	ps := eng.preview.play
	if ps == nil {
		b.Fatal("no play session")
	}
	// The world must be live: not paused, no cut scene, the hero moving.
	t0, p0 := ps.Ticks, ps.pos
	for i := 0; i < 60; i++ {
		benchFrame(eng, win, i)
	}
	if eng.Paused() || ps.cutActive() || ps.Ticks == t0 || ps.pos == p0 {
		b.Fatalf("world not live: paused=%v cut=%v ticks %d->%d pos %v->%v modal=%v page=%v cam=%v locked=%v", eng.Paused(), ps.cutActive(), t0, ps.Ticks, p0, ps.pos, eng.preview.hud.modalOpen(ps.mp.script), eng.preview.hud.pages.Current, ps.cam.Mode, ps.cb.heroLocked())
	}
	b.Logf("%d mission actors", len(eng.preview.mission.actors))
	runtime.GC() // boot garbage must not land in the timed frames
	return eng, win
}

// benchInput runs for 90 frames, then stands for 60.
func benchInput(i int) platform.InputSnapshot {
	in := platform.InputSnapshot{KeysDown: map[platform.Key]bool{}, KeysPressed: map[platform.Key]bool{},
		MouseDown: map[platform.MouseButton]bool{}, Focused: true}
	if i%150 < 90 {
		in.KeysDown[platform.KeyUp] = true
		if i%150 > 45 {
			in.KeysDown[platform.KeyLeft] = true
		}
	}
	return in
}

func benchFrame(eng *Engine, win *platform.HeadlessWindow, i int) {
	win.EnqueueInput(benchInput(i))
	eng.StepFrame(33 * time.Millisecond)
}

func BenchmarkPlayFrame(b *testing.B) {
	eng, win := bootBenchPlay(b)
	dev := win.NullDevice()
	pv := eng.preview
	dur := make([]time.Duration, 0, b.N)
	draws, texUp, meshUp, created, bytes := dev.DrawCalls, dev.TextureUpdates, dev.MeshUpdates, dev.Created(), dev.UploadBytes
	var culled [6]int // units, structures, props, grass, static planes, sectors
	var ms0, ms1 runtime.MemStats
	runtime.ReadMemStats(&ms0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dev.DrawTex = dev.DrawTex[:0]
		t0 := time.Now()
		benchFrame(eng, win, i)
		dur = append(dur, time.Since(t0))
		c, st := pv.cull, pv.stage.Scene.LastStats
		for k, v := range [6]int{c.units, c.structures, c.props, c.grass, st.PlanesCulled, st.FrustumCulled + st.AntiPortalCulled} {
			culled[k] += v
		}
	}
	b.StopTimer()
	runtime.ReadMemStats(&ms1)
	n := float64(b.N)
	for k, name := range []string{"cull-units/op", "cull-structs/op", "cull-props/op", "cull-grass/op", "cull-static/op", "cull-sectors/op"} {
		b.ReportMetric(float64(culled[k])/n, name)
	}
	b.ReportMetric(float64(ms1.NumGC-ms0.NumGC), "gc-total")
	b.ReportMetric(float64(ms1.PauseTotalNs-ms0.PauseTotalNs)/n, "gcpause-ns/op")
	b.ReportMetric(float64(dev.DrawCalls-draws)/n, "draws/op")
	b.ReportMetric(float64(dev.TextureUpdates-texUp)/n, "texupd/op")
	b.ReportMetric(float64(dev.MeshUpdates-meshUp)/n, "meshupd/op")
	b.ReportMetric(float64(dev.Created()-created)/n, "gpunew/op")
	b.ReportMetric(float64(dev.UploadBytes-bytes)/n, "upB/op")
	sort.Slice(dur, func(i, j int) bool { return dur[i] < dur[j] })
	if n := len(dur); n > 0 {
		b.ReportMetric(float64(dur[n*99/100].Nanoseconds()), "p99-ns")
		b.ReportMetric(float64(dur[n-1].Nanoseconds()), "max-ns")
	}
}

// BenchmarkPlayTick is the world update alone (mode 9 Update, no render).
func BenchmarkPlayTick(b *testing.B) {
	eng, _ := bootBenchPlay(b)
	h := eng.Modes.Handler()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		in := benchInput(i)
		if ih, ok := h.(InputHandler); ok {
			ih.Input(in)
		}
		h.Update(33, in)
	}
}

// BenchmarkPlayRender is the draw preparation alone (mode 9 Render on the
// null device: actor planes, HUD draw list, scene passes).
func BenchmarkPlayRender(b *testing.B) {
	eng, win := bootBenchPlay(b)
	h := eng.Modes.Handler()
	b.ReportAllocs()
	b.ResetTimer()
	dev := win.NullDevice()
	for i := 0; i < b.N; i++ {
		dev.DrawTex = dev.DrawTex[:0]
		h.Render(win)
	}
}
