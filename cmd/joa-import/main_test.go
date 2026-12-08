package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFFmpegADR002Profiles(t *testing.T) {
	gotAudio := ffmpegAudioArgs("in.wma", "out.ogg")
	wantAudio := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", "in.wma",
		"-vn",
		"-f", "ogg",
		"-c:a", "libvorbis",
		"-q:a", "6",
		"out.ogg",
	}
	if !reflect.DeepEqual(gotAudio, wantAudio) {
		t.Fatalf("audio args = %v, want %v", gotAudio, wantAudio)
	}

	gotVideo := ffmpegVideoArgs("in.wmv", "out.mpg")
	wantVideo := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", "in.wmv",
		"-f", "mpeg",
		"-c:v", "mpeg1video",
		"-pix_fmt", "yuv420p",
		"-bf", "0",
		"-q:v", "3",
		"-c:a", "mp2",
		"-b:a", "192k",
		"-ar", "44100",
		"out.mpg",
	}
	if !reflect.DeepEqual(gotVideo, wantVideo) {
		t.Fatalf("video args = %v, want %v", gotVideo, wantVideo)
	}
}

func TestDryRunAndMissingFFmpegAndCorruptVerification(t *testing.T) {
	install := t.TempDir()
	cacheDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(install, "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(install, "movie"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(install, "music", "theme.wma"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(install, "movie", "ENLIGHT.WMV"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Dry run succeeds even without FFmpeg.
	var out, errOut bytes.Buffer
	if err := run([]string{"-data", install, "-out", cacheDir, "-dry-run"}, &out, &errOut); err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if !strings.Contains(out.String(), "theme.ogg") || !strings.Contains(out.String(), "ENLIGHT.mpg") {
		t.Fatalf("dry-run output missing expected targets:\n%s", out.String())
	}

	// Missing FFmpeg returns a clear ADR-002 message.
	out.Reset()
	errOut.Reset()
	err := run([]string{"-data", install, "-out", cacheDir, "-ffmpeg", "nonexistent_ffmpeg_binary_xyz"}, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "ADR-002") {
		t.Fatalf("expected ADR-002 error for missing ffmpeg, got: %v", err)
	}

	// Verification decoders reject corrupt files.
	bad := filepath.Join(t.TempDir(), "bad.bin")
	if err := os.WriteFile(bad, []byte("not valid media"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyOggVorbis(bad); err == nil {
		t.Errorf("verifyOggVorbis unexpectedly accepted corrupt bytes")
	}
	if err := verifyMPEGPS(bad); err == nil {
		t.Errorf("verifyMPEGPS unexpectedly accepted corrupt bytes")
	}
}

// TestLiveFFmpegEndToEnd runs a real conversion + pure-Go oggvorbis/mpeg
// verification if ffmpeg is installed on PATH; skips otherwise.
func TestLiveFFmpegEndToEnd(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH; skipping live ADR-002 round-trip test")
	}

	install := t.TempDir()
	cacheDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(install, "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(install, "movie"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Synthesize a 0.2s ASF/WMA audio file and a 0.2s WMV video+audio file.
	wmaPath := filepath.Join(install, "music", "test.wma")
	if out, err := exec.Command(ff, "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=0.2", "-c:a", "wmav2", wmaPath).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg could not synthesize wma: %v (%s)", err, out)
	}
	wmvPath := filepath.Join(install, "movie", "intro.wmv")
	if out, err := exec.Command(ff, "-y",
		"-f", "lavfi", "-i", "testsrc=duration=0.2:size=64x64:rate=25",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=0.2",
		"-c:v", "wmv2", "-c:a", "wmav2", wmvPath).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg could not synthesize wmv: %v (%s)", err, out)
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-data", install, "-out", cacheDir}, &stdout, &stderr); err != nil {
		t.Fatalf("joa-import failed: %v\nstderr:\n%s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "converted=2 skipped=0 failed=0") {
		t.Fatalf("unexpected first-run summary:\n%s", stdout.String())
	}

	// Second run must skip both files via manifest freshness check.
	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"-data", install, "-out", cacheDir}, &stdout, &stderr); err != nil {
		t.Fatalf("second joa-import failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "converted=0 skipped=2 failed=0") {
		t.Fatalf("expected second run to skip cached files:\n%s", stdout.String())
	}
}
