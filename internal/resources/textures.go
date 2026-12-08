package resources

import (
	"fmt"
	"path"
	"strings"

	imgfmt "joanofarc/internal/format/image"
	"joanofarc/internal/resources/vfs"
)

// TextureQuality mirrors the original quality setting (0xA5804A, doc 06 §6,
// Q3.1 resolved) governing the search order across TEXTUREL\, TEXTURE\, and
// TEXTUREH\.
type TextureQuality int

const (
	QualityLow TextureQuality = iota
	QualityMedium
	QualityHigh
)

// SearchDirs returns the texture root directories in the original search order
// for q (doc 06 §6):
//   - Low:    TEXTUREL, TEXTURE, TEXTUREH
//   - Medium: TEXTURE, TEXTUREL, TEXTUREH
//   - High:   TEXTUREH, TEXTURE, TEXTUREL
func (q TextureQuality) SearchDirs() [3]string {
	switch q {
	case QualityLow:
		return [3]string{"TEXTUREL", "TEXTURE", "TEXTUREH"}
	case QualityHigh:
		return [3]string{"TEXTUREH", "TEXTURE", "TEXTUREL"}
	default:
		return [3]string{"TEXTURE", "TEXTUREL", "TEXTUREH"}
	}
}

// textureExts lists the probe order when an asset references a texture name
// without an explicit file extension (e.g. "drygrass_L01", "fang").
var textureExts = []string{".dds", ".tga", ".bmp", ".png", ".jpg", ".jpeg"}

// TextureLoader resolves texture names across the game's texture directories
// (TEXTURE/TEXTUREL/TEXTUREH, TEXTURE/TERRAIN, INT8X6) and decodes DDS, TGA,
// BMP, PNG, and JPEG assets via internal/format/image.
type TextureLoader struct {
	FS      *vfs.FS
	Quality TextureQuality
	Cache   *Cache
}

// NewTextureLoader creates a TextureLoader backed by fsys at the requested quality.
func NewTextureLoader(fsys *vfs.FS, quality TextureQuality) *TextureLoader {
	return &TextureLoader{
		FS:      fsys,
		Quality: quality,
		Cache:   NewCache(),
	}
}

// ResolvePath finds the VFS path for a texture name under quality search rules.
// If extraDirs are supplied (e.g. "INT8X6" or "TEXTURE/TERRAIN"), they are
// searched first before falling back to the quality-ordered texture roots.
func (l *TextureLoader) ResolvePath(name string, extraDirs ...string) (string, bool) {
	if l.FS == nil || name == "" {
		return "", false
	}
	norm := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	norm = strings.TrimLeft(norm, "/")

	// Build candidate relative paths to test.
	var dirs []string
	dirs = append(dirs, extraDirs...)
	for _, d := range l.Quality.SearchDirs() {
		dirs = append(dirs, d)
	}
	dirs = append(dirs, "INT8X6")

	hasExt := path.Ext(norm) != ""

	// 1. Direct path as given (if it already includes a directory or exists at root).
	if p, ok := l.probe(norm, hasExt); ok {
		return p, true
	}

	// 2. Search ordered directories.
	for _, dir := range dirs {
		cand := path.Join(dir, norm)
		if p, ok := l.probe(cand, hasExt); ok {
			return p, true
		}
	}
	return "", false
}

func (l *TextureLoader) probe(cand string, hasExt bool) (string, bool) {
	if e, ok := l.FS.Resolve(cand); ok {
		return e.RelPath, true
	}
	if !hasExt {
		for _, ext := range textureExts {
			if e, ok := l.FS.Resolve(cand + ext); ok {
				return e.RelPath, true
			}
		}
	} else {
		// Mesh texture names sometimes have a 20-byte truncated extension
		// (e.g. "EnglishCamp3Wall01.b") or alternate extension (.bmp vs .dds).
		stem := strings.TrimSuffix(cand, path.Ext(cand))
		for _, ext := range textureExts {
			if e, ok := l.FS.Resolve(stem + ext); ok {
				return e.RelPath, true
			}
		}
	}
	return "", false
}

// ResolveMaskPath locates the companion "#M" highlight/selection mask image
// (name#M.ext) beside name (doc 04 §8).
func (l *TextureLoader) ResolveMaskPath(name string, extraDirs ...string) (string, bool) {
	norm := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	ext := path.Ext(norm)
	stem := strings.TrimSuffix(norm, ext)
	if ext != "" {
		if p, ok := l.ResolvePath(stem+"#M"+ext, extraDirs...); ok {
			return p, true
		}
	}
	return l.ResolvePath(stem+"#M", extraDirs...)
}

// Load resolves and decodes a texture by name, using l.Cache when available.
// Returns the decoded Texture and its resolved VFS path.
func (l *TextureLoader) Load(name string, extraDirs ...string) (*imgfmt.Texture, string, error) {
	relPath, ok := l.ResolvePath(name, extraDirs...)
	if !ok {
		return nil, "", fmt.Errorf("resources: texture %q not found (quality=%d)", name, l.Quality)
	}
	cacheKey := "tex:" + strings.ToLower(relPath)
	if l.Cache != nil {
		if v, hit := l.Cache.Get(cacheKey); hit {
			if tex, ok := v.(*imgfmt.Texture); ok {
				return tex, relPath, nil
			}
		}
	}
	b, err := l.FS.ReadFile(relPath)
	if err != nil {
		return nil, "", fmt.Errorf("resources: read texture %s: %w", relPath, err)
	}
	tex, err := imgfmt.DecodeByExt(b, path.Ext(relPath))
	if err != nil {
		return nil, "", fmt.Errorf("resources: decode texture %s: %w", relPath, err)
	}
	if l.Cache != nil {
		l.Cache.Put(cacheKey, tex)
	}
	return tex, relPath, nil
}
