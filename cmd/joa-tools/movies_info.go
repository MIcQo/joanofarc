package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// startupMovies are the files mode 14 reads (ui-flow-audit 1.2, 0x6D6370).
var startupMovies = []string{`MOVIE\ENLIGHT.WMV`, `MOVIE\INTRO.WMV`}

// runMoviesInfo reports whether the startup movies resolve: the install's
// original .WMV and the ADR-002 converted .mpg that the game actually plays
// (media cache layer, written by joa-import).
func runMoviesInfo(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("movies-info", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	data := fs.String("data", "", "install directory (default JOA_DATA_DIR)")
	cache := fs.String("media-cache", "", "media cache directory (default per-user cache)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root := *data
	if root == "" {
		root = os.Getenv("JOA_DATA_DIR")
	}
	if root == "" {
		return fmt.Errorf("movies-info: set -data or JOA_DATA_DIR")
	}
	cacheDir := *cache
	if cacheDir == "" {
		dirs, err := vfs.DefaultUserDirs()
		if err != nil {
			return err
		}
		cacheDir = dirs.MediaCacheDir
	}
	v, err := vfs.New(vfs.Options{InstallDir: root, MediaCacheDir: cacheDir})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "install:     %s\nmedia cache: %s\n", root, cacheDir)
	playable := 0
	for _, orig := range startupMovies {
		src := "missing"
		if e, ok := v.Resolve(orig); ok {
			src = fmt.Sprintf("install (%s)", e.RelPath)
		}
		conv := "not converted"
		if rel, kind, ok := resources.ConvertedRelPath(orig); ok && kind == "video" {
			if e, ok := v.Resolve(rel); ok {
				conv = fmt.Sprintf("%s (%s)", e.Layer, e.RelPath)
				playable++
			}
		}
		fmt.Fprintf(stdout, "%-18s original: %-34s converted: %s\n", orig, src, conv)
	}
	logo := "missing (the logo card is skipped)"
	if e, ok := v.Resolve("int8x6/trevor.dds"); ok {
		logo = "install (" + e.RelPath + ")"
	}
	fmt.Fprintf(stdout, "%-18s %s\n", "TREVOR logo:", logo)
	if playable == len(startupMovies) {
		fmt.Fprintln(stdout, "result: the startup movies will play")
	} else {
		fmt.Fprintf(stdout, "result: %d of %d movies will play; run joa-import (needs ffmpeg) to convert MOVIE\\*.WMV into the media cache\n", playable, len(startupMovies))
	}
	return nil
}
