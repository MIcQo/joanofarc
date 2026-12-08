package vfs

import (
	"os"
	"path/filepath"
	"runtime"
)

// UserDirs holds the per-user writable directories outside the read-only
// game installation (docs/07-go-architecture.md §2 ADR-002, §6).
type UserDirs struct {
	// ConfigDir stores joa.toml and user preferences.
	ConfigDir string
	// SaveDir stores Go-managed saves, Player.dat, and CONFIG.DAT.
	SaveDir string
	// MediaCacheDir stores ADR-002 converted media (.ogg music, .mpg movies).
	MediaCacheDir string
	// CacheDir stores general runtime caches.
	CacheDir string
}

// DefaultUserDirs resolves platform-appropriate per-user directories without
// creating them on disk:
//   - Windows: %LOCALAPPDATA%\joa\{config,saves,media,cache}
//   - Linux/macOS: XDG_*_HOME/joa (falling back to ~/.config, ~/.local/share, ~/.cache)
func DefaultUserDirs() (UserDirs, error) {
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			cfg, err := os.UserConfigDir()
			if err != nil {
				return UserDirs{}, err
			}
			base = cfg
		}
		root := filepath.Join(base, "joa")
		return UserDirs{
			ConfigDir:     root,
			SaveDir:       filepath.Join(root, "saves"),
			MediaCacheDir: filepath.Join(root, "media"),
			CacheDir:      filepath.Join(root, "cache"),
		}, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return UserDirs{}, err
	}

	cfgBase := os.Getenv("XDG_CONFIG_HOME")
	if cfgBase == "" {
		cfgBase = filepath.Join(home, ".config")
	}
	dataBase := os.Getenv("XDG_DATA_HOME")
	if dataBase == "" {
		dataBase = filepath.Join(home, ".local", "share")
	}
	cacheBase := os.Getenv("XDG_CACHE_HOME")
	if cacheBase == "" {
		cacheBase = filepath.Join(home, ".cache")
	}

	return UserDirs{
		ConfigDir:     filepath.Join(cfgBase, "joa"),
		SaveDir:       filepath.Join(dataBase, "joa", "saves"),
		MediaCacheDir: filepath.Join(cacheBase, "joa", "media"),
		CacheDir:      filepath.Join(cacheBase, "joa"),
	}, nil
}

// Ensure creates all user directories if they do not exist.
func (d UserDirs) Ensure() error {
	for _, dir := range []string{d.ConfigDir, d.SaveDir, d.MediaCacheDir, d.CacheDir} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// InterchangeSaveDir returns the original install's SAVE directory when the
// user explicitly opts into retail save interchange (doc 07 §6).
func InterchangeSaveDir(installDir string) string {
	return filepath.Join(installDir, "SAVE")
}
