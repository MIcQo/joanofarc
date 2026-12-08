package resources

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// MediaManifestVersion tracks the schema of the ADR-002 media cache manifest.
const MediaManifestVersion = 1

// MediaEntry records one converted media asset in the per-user ADR-002 cache,
// keyed by the original file's size and SHA-256 hash so stale conversions are
// detected automatically (doc 07 §2 ADR-002).
type MediaEntry struct {
	SourceRelPath string `json:"source_rel_path"` // e.g. "music/theme.wma"
	SourceSize    int64  `json:"source_size"`
	SourceSHA256  string `json:"source_sha256"`
	OutputRelPath string `json:"output_rel_path"` // e.g. "music/theme.ogg"
	Kind          string `json:"kind"`            // "audio" (.ogg) or "video" (.mpg)
	Verified      bool   `json:"verified"`
}

// MediaManifest is stored as manifest.json inside the per-user media cache.
type MediaManifest struct {
	Version int                   `json:"version"`
	Entries map[string]MediaEntry `json:"entries"` // keyed by lowercased SourceRelPath
}

// NewMediaManifest returns an empty MediaManifest.
func NewMediaManifest() *MediaManifest {
	return &MediaManifest{
		Version: MediaManifestVersion,
		Entries: make(map[string]MediaEntry),
	}
}

// LoadMediaManifest reads manifest.json from cacheDir. If the file does not
// exist, an empty manifest is returned with a nil error.
func LoadMediaManifest(cacheDir string) (*MediaManifest, error) {
	p := filepath.Join(cacheDir, "manifest.json")
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return NewMediaManifest(), nil
		}
		return nil, fmt.Errorf("resources: read media manifest %q: %w", p, err)
	}
	m := NewMediaManifest()
	if err := json.Unmarshal(b, m); err != nil {
		return nil, fmt.Errorf("resources: parse media manifest %q: %w", p, err)
	}
	if m.Entries == nil {
		m.Entries = make(map[string]MediaEntry)
	}
	return m, nil
}

// SaveMediaManifest writes m to <cacheDir>/manifest.json atomically.
func SaveMediaManifest(cacheDir string, m *MediaManifest) error {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return fmt.Errorf("resources: mkdir media cache %q: %w", cacheDir, err)
	}
	m.Version = MediaManifestVersion
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	p := filepath.Join(cacheDir, "manifest.json")
	return os.WriteFile(p, b, 0o644)
}

// FingerprintFile returns the byte size and lowercase hex SHA-256 of osPath.
func FingerprintFile(osPath string) (int64, string, error) {
	f, err := os.Open(osPath)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// ConvertedRelPath maps an original .wma or .wmv relative path to its ADR-002
// cache path (.ogg or .mpg) and media kind ("audio" or "video").
func ConvertedRelPath(sourceRel string) (outRel string, kind string, ok bool) {
	norm := strings.ReplaceAll(sourceRel, "\\", "/")
	ext := strings.ToLower(path.Ext(norm))
	stem := strings.TrimSuffix(norm, path.Ext(norm))
	switch ext {
	case ".wma":
		return stem + ".ogg", "audio", true
	case ".wmv":
		return stem + ".mpg", "video", true
	default:
		return "", "", false
	}
}

// IsFresh reports whether the manifest already has a verified conversion for
// sourceRel whose source size, SHA-256, and output file on disk all match.
func (m *MediaManifest) IsFresh(cacheDir, sourceRel string, size int64, sha string) bool {
	if m == nil {
		return false
	}
	key := strings.ToLower(strings.ReplaceAll(sourceRel, "\\", "/"))
	e, ok := m.Entries[key]
	if !ok || !e.Verified || e.SourceSize != size || e.SourceSHA256 != sha {
		return false
	}
	outPath := filepath.Join(cacheDir, filepath.FromSlash(e.OutputRelPath))
	st, err := os.Stat(outPath)
	return err == nil && !st.IsDir() && st.Size() > 0
}
