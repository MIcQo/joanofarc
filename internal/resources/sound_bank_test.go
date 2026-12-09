package resources

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"joanofarc/internal/resources/vfs"
)

func dataFS(t *testing.T) *vfs.FS {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Skipf("game data not available: %v", err)
	}
	return fsys
}

func TestSoundRowsAndBankAgainstShippedData(t *testing.T) {
	fsys := dataFS(t)
	std, err := LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	bank, err := OpenSoundBank(fsys)
	if err != nil {
		t.Fatal(err)
	}
	defer bank.Close()
	if len(std.Sound) != 505 {
		t.Fatalf("SOUND rows = %d, want 505", len(std.Sound))
	}
	loops, mains := 0, 0
	for _, r := range std.Sound {
		if !bank.Has(r.WaveFile) { // upper-cased exact lookup (g9 Q3.7)
			t.Errorf("SOUND %s: WAVE_FILE %q missing from WAVE.RES", r.SoundCode, r.WaveFile)
		}
		loops += r.LoopFlag
		mains += r.MainChar
	}
	if loops == 0 || mains == 0 {
		t.Fatalf("Y/N flags not parsed: LOOP_FLAG rows %d, MAIN_CHAR rows %d", loops, mains)
	}

	hit, ok := std.SoundByCode("HIT_H")
	if !ok || hit.ID != 89 || hit.WFRandMax != 5 {
		t.Fatalf("HIT_H row = %+v", hit)
	}
	pcm, err := bank.DecodeRow(hit)
	if err != nil {
		t.Fatal(err)
	}
	if pcm.Channels != 1 || pcm.BitsPerSample != 16 || pcm.Frames() == 0 {
		t.Fatalf("HIT_H clip = %d ch, %d bit, %d frames", pcm.Channels, pcm.BitsPerSample, pcm.Frames())
	}
	// Stereo bank entries are the RTS barks (S10 section 3).
	bark, ok := std.SoundByCode("CRITATT")
	if !ok {
		t.Fatal("CRITATT missing")
	}
	if p, err := bank.DecodeRow(bark); err != nil || p.Channels != 2 || bark.MinDist != 10000 || bark.MaxDist != 15000 {
		t.Fatalf("CRITATT: %+v channels %v err %v", bark, p, err)
	}
	if again, _ := bank.DecodeRow(hit); again != pcm {
		t.Fatal("decoded clips are not cached")
	}
	if _, err := bank.Decode("no_such_sound"); err == nil {
		t.Fatal("missing entry decoded")
	}
}

func TestVoiceBankAgainstShippedData(t *testing.T) {
	fsys := dataFS(t)
	vb, err := OpenVoiceBank(fsys, ScriptBaseName("script/scenario/S1L1_tactic.sce"))
	if err != nil {
		t.Fatal(err)
	}
	defer vb.Close()
	if vb.Len() != 5 {
		t.Fatalf("voice records = %d, want 5", vb.Len())
	}
	// "[0014N]text" resolves by number: atoi(arg+1) == 14.
	line := LineID("[0014N]Your sword is at your disposal")
	if line != 14 {
		t.Fatalf("line id = %d", line)
	}
	id, ok := vb.Find(line)
	if !ok || id < VoiceIDBase || id >= VoiceIDBase+vb.Len() {
		t.Fatalf("Find(14) = %#x %v", id, ok)
	}
	// ids are the hash-sorted positions: 1, 13, 14, 34, 37 -> 0x4001..0x4005.
	if want := VoiceIDBase + 2; id != want {
		t.Fatalf("line 14 id = %#x, want %#x", id, want)
	}
	pcm, err := vb.Decode(id)
	if err != nil {
		t.Fatal(err)
	}
	if pcm.Channels != 2 || pcm.SampleRate != 11025 || pcm.Frames() == 0 {
		t.Fatalf("voice clip = %d ch @ %d Hz", pcm.Channels, pcm.SampleRate)
	}
	if row, ok := vb.Row(id); !ok || row.MinDist != 10000 || row.MaxDist != 15000 || row.Rolloff != 1 || row.WFRandMax != 1 {
		t.Fatalf("voice row = %+v", row)
	}
	if _, ok := vb.Find(9999); ok {
		t.Fatal("unknown line resolved")
	}
	if _, err := OpenVoiceBank(fsys, "NoSuchScenario"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing voice RES error = %v", err)
	}
}

func TestStageTriggersAgainstShippedData(t *testing.T) {
	fsys := dataFS(t)
	trigs, err := LoadStageTriggers(fsys, "map/scenario1/S1L1.stg")
	if err != nil {
		t.Fatal(err)
	}
	var amb *StageTrigger
	for i := range trigs {
		if trigs[i].Type == "TRIGGER_PLAY_AMB_SOUND" {
			amb = &trigs[i]
		}
	}
	if len(trigs) != 3 || amb == nil {
		t.Fatalf("triggers = %+v", trigs)
	}
	if !amb.IsSound() || amb.Code != "WATER_F" || amb.Radius != 2000 || amb.Pos != [3]float32{3868, 10147, -462} {
		t.Fatalf("ambient trigger = %+v", *amb)
	}
	std, err := LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := std.SoundByCode(amb.Code); !ok {
		t.Fatalf("trigger sound %q is not a SOUND row", amb.Code)
	}
}

func TestMusicRowsAndConversionLookup(t *testing.T) {
	fsys := dataFS(t)
	std, err := LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(std.Music) != 42 {
		t.Fatalf("MUSIC rows = %d", len(std.Music))
	}
	// The ADR-002 conversion is a cache layer: absent unless joa-import ran.
	_, err = DecodeMusic(fsys, std.Music[0])
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("DecodeMusic: %v", err)
	}
}

// DecodeMusic reads music/<stem>.ogg through the media-cache layer.
func TestDecodeMusicFromMediaCache(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	install, cache := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(cache, "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(cache, "music", "tone.ogg")
	cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=0.3", "-ac", "2", "-c:a", "libvorbis", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg cannot encode vorbis: %v %s", err, b)
	}
	fsys, err := vfs.New(vfs.Options{InstallDir: install, MediaCacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := DecodeMusic(fsys, MusicRow{Filename: "tone.wma"})
	if err != nil {
		t.Fatal(err)
	}
	if pcm.Channels != 2 || pcm.Frames() < 10000 {
		t.Fatalf("decoded %d ch, %d frames", pcm.Channels, pcm.Frames())
	}
	if _, err := DecodeMusic(fsys, MusicRow{Filename: "absent.wma"}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("absent conversion error = %v", err)
	}
}
