// Command joa-import converts user-owned WMA music/ambience and WMV movies
// into the per-user ADR-002 media cache (.ogg Vorbis and .mpg MPEG-1/MP2)
// using the user's own FFmpeg binary, and verifies every output with the same
// pure-Go decoders used at runtime (docs/07-go-architecture.md §2 ADR-002).
//
// The game installation is opened read-only and never modified.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gen2brain/mpeg"
	"github.com/jfreymuth/oggvorbis"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "joa-import: %v\n", err)
		os.Exit(1)
	}
}

// ffmpegAudioArgs returns the exact ADR-002 FFmpeg arguments for .wma -> .ogg
// (docs/07-go-architecture.md §2).
func ffmpegAudioArgs(inPath, outPath string) []string {
	return []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", inPath,
		"-vn",
		"-f", "ogg",
		"-c:a", "libvorbis",
		"-q:a", "6",
		outPath,
	}
}

// ffmpegVideoArgs returns the exact ADR-002 FFmpeg arguments for .wmv -> .mpg
// (MPEG-1 video without B-frames + MP2 44.1 kHz audio in MPEG-PS container,
// required by github.com/gen2brain/mpeg; docs/07-go-architecture.md §2).
func ffmpegVideoArgs(inPath, outPath string) []string {
	return []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", inPath,
		"-f", "mpeg",
		"-c:v", "mpeg1video",
		"-pix_fmt", "yuv420p",
		"-bf", "0",
		"-q:v", "3",
		"-c:a", "mp2",
		"-b:a", "192k",
		"-ar", "44100",
		outPath,
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("joa-import", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dataDir := fs.String("data", "", "path to the read-only Joan of Arc install directory (defaults to JOA_DATA_DIR)")
	outDir := fs.String("out", "", "destination media cache directory (defaults to user cache dir)")
	ffmpegBin := fs.String("ffmpeg", "ffmpeg", "path to the ffmpeg executable")
	force := fs.Bool("force", false, "reconvert files even if already fresh in manifest.json")
	dryRun := fs.Bool("dry-run", false, "list files that would be converted without running ffmpeg")

	if err := fs.Parse(args); err != nil {
		return err
	}

	root := *dataDir
	if root == "" {
		root = os.Getenv("JOA_DATA_DIR")
	}
	if root == "" {
		return fmt.Errorf("install directory not specified (pass -data DIR or set JOA_DATA_DIR)")
	}

	cacheDir := *outDir
	if cacheDir == "" {
		userDirs, err := vfs.DefaultUserDirs()
		if err != nil {
			return fmt.Errorf("resolve user cache dir: %w", err)
		}
		cacheDir = userDirs.MediaCacheDir
	}

	v, err := vfs.OpenDir(root)
	if err != nil {
		return fmt.Errorf("open install dir: %w", err)
	}

	// Quick sanity check that this looks like an install (warn if core files absent).
	if !v.Exists("Resource/STD.SET") {
		fmt.Fprintf(stderr, "WARNING: Resource/STD.SET not found under %q\n", root)
	}

	mediaFiles := v.Glob(".wma", ".wmv")
	if len(mediaFiles) == 0 {
		fmt.Fprintf(stdout, "No .wma or .wmv files found under %q.\n", root)
		return nil
	}

	ffmpegPath := *ffmpegBin
	if !*dryRun {
		resolved, err := exec.LookPath(ffmpegPath)
		if err != nil {
			return fmt.Errorf("ffmpeg executable %q not found on PATH (%w); install FFmpeg to import music/movies (the game still runs without converted media per ADR-002)", ffmpegPath, err)
		}
		ffmpegPath = resolved
	}

	manifest, err := resources.LoadMediaManifest(cacheDir)
	if err != nil {
		return err
	}

	var converted, skipped, failed int
	for _, entry := range mediaFiles {
		outRel, kind, ok := resources.ConvertedRelPath(entry.RelPath)
		if !ok {
			continue
		}
		size, sha, err := resources.FingerprintFile(entry.OSPath)
		if err != nil {
			fmt.Fprintf(stderr, "ERROR: fingerprint %s: %v\n", entry.RelPath, err)
			failed++
			continue
		}

		if !*force && manifest.IsFresh(cacheDir, entry.RelPath, size, sha) {
			skipped++
			continue
		}

		outPath := filepath.Join(cacheDir, filepath.FromSlash(outRel))
		if *dryRun {
			fmt.Fprintf(stdout, "[dry-run] %s -> %s (%s)\n", entry.RelPath, outPath, kind)
			converted++
			continue
		}

		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			fmt.Fprintf(stderr, "ERROR: mkdir %s: %v\n", filepath.Dir(outPath), err)
			failed++
			continue
		}

		tmpPath := outPath + ".tmp"
		_ = os.Remove(tmpPath)

		var ffArgs []string
		if kind == "audio" {
			ffArgs = ffmpegAudioArgs(entry.OSPath, tmpPath)
		} else {
			ffArgs = ffmpegVideoArgs(entry.OSPath, tmpPath)
		}

		var ffStderr bytes.Buffer
		cmd := exec.Command(ffmpegPath, ffArgs...)
		cmd.Stderr = &ffStderr
		if err := cmd.Run(); err != nil {
			_ = os.Remove(tmpPath)
			fmt.Fprintf(stderr, "ERROR: ffmpeg failed for %s: %v (%s)\n", entry.RelPath, err, strings.TrimSpace(ffStderr.String()))
			failed++
			continue
		}

		// Verify with the exact pure-Go decoder before marking valid (ADR-002).
		var verifyErr error
		if kind == "audio" {
			verifyErr = verifyOggVorbis(tmpPath)
		} else {
			verifyErr = verifyMPEGPS(tmpPath)
		}
		if verifyErr != nil {
			_ = os.Remove(tmpPath)
			fmt.Fprintf(stderr, "ERROR: decoder verification failed for %s: %v\n", entry.RelPath, verifyErr)
			failed++
			continue
		}

		if err := os.Rename(tmpPath, outPath); err != nil {
			_ = os.Remove(tmpPath)
			fmt.Fprintf(stderr, "ERROR: rename %s -> %s: %v\n", tmpPath, outPath, err)
			failed++
			continue
		}

		key := strings.ToLower(strings.ReplaceAll(entry.RelPath, "\\", "/"))
		manifest.Entries[key] = resources.MediaEntry{
			SourceRelPath: entry.RelPath,
			SourceSize:    size,
			SourceSHA256:  sha,
			OutputRelPath: outRel,
			Kind:          kind,
			Verified:      true,
		}
		converted++
		fmt.Fprintf(stdout, "OK  %s -> %s\n", entry.RelPath, outRel)
	}

	if !*dryRun {
		if err := resources.SaveMediaManifest(cacheDir, manifest); err != nil {
			return err
		}
	}

	fmt.Fprintf(stdout, "Summary: converted=%d skipped=%d failed=%d (cache=%s)\n", converted, skipped, failed, cacheDir)
	if failed > 0 {
		return fmt.Errorf("%d file(s) failed conversion or verification", failed)
	}
	return nil
}

// verifyOggVorbis opens path with github.com/jfreymuth/oggvorbis and confirms
// valid stream parameters plus decodable PCM samples.
func verifyOggVorbis(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	r, err := oggvorbis.NewReader(f)
	if err != nil {
		return fmt.Errorf("oggvorbis.NewReader: %w", err)
	}
	if r.Channels() <= 0 || r.SampleRate() <= 0 {
		return fmt.Errorf("invalid Vorbis format: channels=%d rate=%d", r.Channels(), r.SampleRate())
	}
	buf := make([]float32, 4096)
	n, err := r.Read(buf)
	if n == 0 && err != nil && err != io.EOF {
		return fmt.Errorf("oggvorbis.Read: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("oggvorbis decoded 0 samples")
	}
	return nil
}

// verifyMPEGPS opens path with github.com/gen2brain/mpeg and confirms valid
// MPEG-1 headers and at least one decodable video frame.
func verifyMPEGPS(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	dec, err := mpeg.New(f)
	if err != nil {
		return fmt.Errorf("mpeg.New: %w", err)
	}
	if dec.Width() <= 0 || dec.Height() <= 0 {
		return fmt.Errorf("invalid MPEG-1 dimensions %dx%d", dec.Width(), dec.Height())
	}
	frame := dec.DecodeVideo()
	if frame == nil {
		return fmt.Errorf("mpeg.DecodeVideo returned nil first frame")
	}
	return nil
}
