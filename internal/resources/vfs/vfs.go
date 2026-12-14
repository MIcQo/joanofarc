// Package vfs implements the read-only, case-insensitive virtual file system
// over the user's Joan of Arc install directory, optional override directory,
// and ADR-002 media cache overlay (docs/02-architecture.md §9.3,
// docs/07-go-architecture.md §6, S04 §7).
package vfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Layer identifies which backing directory resolved a path.
type Layer int

const (
	LayerInstall Layer = iota
	LayerMediaCache
	LayerOverride
)

func (l Layer) String() string {
	switch l {
	case LayerInstall:
		return "install"
	case LayerMediaCache:
		return "media-cache"
	case LayerOverride:
		return "override"
	default:
		return fmt.Sprintf("Layer(%d)", int(l))
	}
}

// Entry is one indexed file in the VFS.
type Entry struct {
	// RelPath is the normalized slash-separated relative path (preserving the
	// winning on-disk casing after Windows-1252 -> UTF-8 decoding).
	RelPath string
	// OSPath is the absolute/real filesystem path used to open the file read-only.
	OSPath string
	// Layer indicates whether the entry came from override, media cache, or install.
	Layer Layer
}

// Options configures a new VFS instance.
type Options struct {
	// InstallDir is the read-only root of the user's game installation (required).
	InstallDir string
	// OverrideDir is an optional overlay directory (for mods or tests) that
	// takes precedence over InstallDir.
	OverrideDir string
	// MediaCacheDir is an optional ADR-002 converted-media cache directory
	// (.ogg music/ambience, .mpg movies).
	MediaCacheDir string
}

// FS is a read-only, case-insensitive, layered virtual file system.
// It implements fs.FS, fs.ReadFileFS, and fs.StatFS.
type FS struct {
	installDir    string
	overrideDir   string
	mediaCacheDir string

	// index maps canonical lower-cased UTF-8 slash paths to their winning Entry.
	index map[string]Entry
	// keys is a sorted slice of canonical keys for deterministic iteration.
	keys []string

	// readCache, when non-nil (enabled via EnableReadCache on immutable roots),
	// caches file bytes by OSPath to avoid repeated open/read syscalls.
	readCache *sync.Map
}

// EnableReadCache enables an in-memory byte cache for ReadFile on this VFS
// instance. Call only before concurrent use on an immutable directory tree.
func (v *FS) EnableReadCache() {
	if v.readCache == nil {
		v.readCache = &sync.Map{}
	}
}

var (
	_ fs.FS         = (*FS)(nil)
	_ fs.ReadFileFS = (*FS)(nil)
	_ fs.StatFS     = (*FS)(nil)
)

// OpenDir builds a VFS rooted at installDir with no overlays.
func OpenDir(installDir string) (*FS, error) {
	return New(Options{InstallDir: installDir})
}

// New indexes the install directory and any configured overlays once.
// Precedence from highest to lowest: OverrideDir > MediaCacheDir > InstallDir.
// Within each layer, if two files differ only by case (possible on Linux),
// the lexicographically smallest relative path wins deterministically.
func New(opts Options) (*FS, error) {
	if opts.InstallDir == "" {
		return nil, errors.New("vfs: InstallDir is required")
	}
	info, err := os.Stat(opts.InstallDir)
	if err != nil {
		return nil, fmt.Errorf("vfs: stat install dir %q: %w", opts.InstallDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("vfs: install path %q is not a directory", opts.InstallDir)
	}

	v := &FS{
		installDir:    opts.InstallDir,
		overrideDir:   opts.OverrideDir,
		mediaCacheDir: opts.MediaCacheDir,
		index:         make(map[string]Entry),
	}

	if err := v.indexLayer(opts.InstallDir, LayerInstall, true); err != nil {
		return nil, err
	}
	if opts.MediaCacheDir != "" {
		if st, err := os.Stat(opts.MediaCacheDir); err == nil && st.IsDir() {
			if err := v.indexLayer(opts.MediaCacheDir, LayerMediaCache, false); err != nil {
				return nil, err
			}
		}
	}
	if opts.OverrideDir != "" {
		if st, err := os.Stat(opts.OverrideDir); err == nil && st.IsDir() {
			if err := v.indexLayer(opts.OverrideDir, LayerOverride, false); err != nil {
				return nil, err
			}
		}
	}

	v.keys = make([]string, 0, len(v.index))
	for k := range v.index {
		v.keys = append(v.keys, k)
	}
	sort.Strings(v.keys)
	return v, nil
}

func (v *FS) indexLayer(root string, layer Layer, skipDevDirs bool) error {
	layerEntries := make(map[string]Entry)
	err := filepath.WalkDir(root, func(osPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if skipDevDirs && osPath != root && filepath.Dir(osPath) == root {
				low := strings.ToLower(d.Name())
				if low == "src" || low == "re" || low == ".git" {
					return filepath.SkipDir
				}
			}
			return nil
		}
		relOS, err := filepath.Rel(root, osPath)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(relOS)
		decoded := decodeNameWin1252(relSlash)
		key, ok := canonicalKey(decoded)
		if !ok {
			return nil
		}
		cand := Entry{
			RelPath: decoded,
			OSPath:  osPath,
			Layer:   layer,
		}
		if prev, exists := layerEntries[key]; !exists || cand.RelPath < prev.RelPath {
			// Deterministic tie-break when two files differ only in case.
			layerEntries[key] = cand
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("vfs: index %s (%q): %w", layer, root, err)
	}
	for k, e := range layerEntries {
		v.index[k] = e
	}
	return nil
}

// Root returns the configured read-only install directory.
func (v *FS) Root() string {
	return v.installDir
}

// OverrideDir returns the configured override overlay directory (may be empty).
func (v *FS) OverrideDir() string {
	return v.overrideDir
}

// MediaCacheDir returns the configured ADR-002 media cache directory (may be empty).
func (v *FS) MediaCacheDir() string {
	return v.mediaCacheDir
}

// Resolve maps a game path (backslashes or forward slashes, any casing) to its
// indexed Entry without opening the file.
func (v *FS) Resolve(name string) (Entry, bool) {
	key, ok := canonicalKey(decodeNameWin1252(name))
	if !ok {
		return Entry{}, false
	}
	e, found := v.index[key]
	return e, found
}

// Exists reports whether name exists in any VFS layer.
func (v *FS) Exists(name string) bool {
	_, ok := v.Resolve(name)
	return ok
}

// Open opens the named file read-only, satisfying fs.FS.
func (v *FS) Open(name string) (fs.File, error) {
	return v.OpenFile(name)
}

// OpenFile opens the named file read-only as an *os.File (which implements
// io.ReaderAt for zero-copy RES bank reading, S04 §7).
func (v *FS) OpenFile(name string) (*os.File, error) {
	e, ok := v.Resolve(name)
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	f, err := os.Open(e.OSPath)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return f, nil
}

// ReadFile reads the entire named file read-only, satisfying fs.ReadFileFS.
func (v *FS) ReadFile(name string) ([]byte, error) {
	e, ok := v.Resolve(name)
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	if v.readCache != nil {
		if cached, hit := v.readCache.Load(e.OSPath); hit {
			src := cached.([]byte)
			return append([]byte(nil), src...), nil
		}
	}
	b, err := os.ReadFile(e.OSPath)
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: err}
	}
	if v.readCache != nil && len(b) <= 4<<20 {
		v.readCache.LoadOrStore(e.OSPath, append([]byte(nil), b...))
	}
	return b, nil
}

// Stat returns file info for the named file, satisfying fs.StatFS.
func (v *FS) Stat(name string) (fs.FileInfo, error) {
	e, ok := v.Resolve(name)
	if !ok {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	fi, err := os.Stat(e.OSPath)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return fi, nil
}

// Files returns all indexed entries in deterministic canonical order.
func (v *FS) Files() []Entry {
	out := make([]Entry, len(v.keys))
	for i, k := range v.keys {
		out[i] = v.index[k]
	}
	return out
}

// Glob returns all indexed entries whose file extension matches any of exts
// (case-insensitively, e.g. ".res", ".set").
func (v *FS) Glob(exts ...string) []Entry {
	want := make(map[string]bool, len(exts))
	for _, ext := range exts {
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		want[strings.ToLower(ext)] = true
	}
	var out []Entry
	for _, k := range v.keys {
		if want[strings.ToLower(path.Ext(k))] {
			out = append(out, v.index[k])
		}
	}
	return out
}

// canonicalKey normalizes backslashes, cleans the path, rejects traversal
// (".."), and lowercases it for case-insensitive lookup.
func canonicalKey(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	s := strings.ReplaceAll(raw, "\\", "/")
	// Strip leading slashes so game paths like "\RESOURCE\STD.SET" resolve cleanly.
	s = strings.TrimLeft(s, "/")
	if s == "" {
		return "", false
	}
	// Reject explicit traversal segments before path.Clean collapses them.
	for _, seg := range strings.Split(s, "/") {
		if seg == ".." {
			return "", false
		}
	}
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		return "", false
	}
	return strings.ToLower(cleaned), true
}

// decodeNameWin1252 converts non-UTF-8 Windows-1252 path bytes into UTF-8.
// Already-valid UTF-8 paths are returned unchanged.
func decodeNameWin1252(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	out, err := charmap.Windows1252.NewDecoder().String(s)
	if err != nil {
		return s
	}
	return out
}
