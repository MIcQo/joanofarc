// Package arch enforces the module import graph and CGO isolation rules
// documented in docs/07-go-architecture.md §3 and §11.
package arch

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "joanofarc/"

// allowedInternal maps a package layer prefix to the internal layer prefixes
// it is permitted to import (in addition to its own layer subtree).
// Mirrors the dependency table in docs/07-go-architecture.md §3.
var allowedInternal = map[string][]string{
	"internal/rules":      nil,
	"internal/engine/rng": nil,
	"internal/format":     nil, // leaf codecs: stdlib + golang.org/x/text only
	"internal/platform":   nil, // CGO boundary: no internal dependencies
	"internal/resources":  {"internal/format"},
	"internal/entities":   {"internal/resources", "internal/rules"},
	"internal/animation":  {"internal/resources", "internal/entities"},
	"internal/ai":         {"internal/rules"},
	"internal/world":      {"internal/resources", "internal/entities", "internal/rules", "internal/engine/rng"},
	"internal/physics":    {"internal/world", "internal/entities", "internal/resources", "internal/rules", "internal/engine/rng"},
	"internal/input":      {"internal/resources", "internal/platform"},
	"internal/audio":      {"internal/resources", "internal/platform", "internal/engine/rng"},
	"internal/rendering":  {"internal/resources", "internal/platform", "internal/rules"},
	"internal/ui":         {"internal/resources", "internal/rendering", "internal/rules"},
	"internal/gameplay":   {"internal/format", "internal/ai", "internal/entities", "internal/world", "internal/physics", "internal/animation", "internal/audio", "internal/resources", "internal/rules", "internal/engine/rng"},
	"internal/savecompat": {"internal/format"},
	"internal/engine": {
		"internal/engine/rng",
		"internal/rules",
		"internal/ai",
		"internal/format",
		"internal/resources",
		"internal/platform",
		"internal/entities",
		"internal/animation",
		"internal/world",
		"internal/physics",
		"internal/input",
		"internal/audio",
		"internal/rendering",
		"internal/ui",
		"internal/gameplay",
		"internal/savecompat",
	},
	"cmd/game":       {"internal/engine"},
	"cmd/joa-tools":  {"internal/format", "internal/resources", "internal/savecompat", "internal/rendering", "internal/platform", "internal/rules"},
	"cmd/joa-import": {"internal/format", "internal/resources", "internal/savecompat"},
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate go.mod above working directory")
		}
		dir = parent
	}
}

// classifyLayer maps a relative package path (e.g. "internal/format/res")
// to its governing rule layer (e.g. "internal/format").
func classifyLayer(relPkg string) (string, bool) {
	// Longest-prefix match so "internal/engine/rng" matches before "internal/engine".
	best := ""
	for layer := range allowedInternal {
		if relPkg == layer || strings.HasPrefix(relPkg, layer+"/") {
			if len(layer) > len(best) {
				best = layer
			}
		}
	}
	return best, best != ""
}

func matchesLayer(relPkg, layer string) bool {
	return relPkg == layer || strings.HasPrefix(relPkg, layer+"/")
}

func isStdlib(imp string) bool {
	// Standard library packages do not have a dot in their first path segment.
	first, _, _ := strings.Cut(imp, "/")
	return !strings.Contains(first, ".") && imp != "C"
}

func TestImportRules(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	checkedFiles := 0

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "vendor" || name == "testdata-local" {
				return filepath.SkipDir
			}
			rel, _ := filepath.Rel(root, p)
			relSlash := filepath.ToSlash(rel)
			if relSlash == "tools/spikes" || strings.HasPrefix(relSlash, "tools/spikes/") {
				return filepath.SkipDir
			}
			if relSlash == "tests" || strings.HasPrefix(relSlash, "tests/") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}

		relDir, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return err
		}
		pkgRel := filepath.ToSlash(relDir)
		layer, known := classifyLayer(pkgRel)
		if !known {
			t.Errorf("%s: package %q is not registered in doc 07 §3 import-rules table", filepath.ToSlash(p), pkgRel)
			return nil
		}

		fileAST, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if err != nil {
			t.Errorf("parse %s: %v", p, err)
			return nil
		}
		checkedFiles++

		for _, impSpec := range fileAST.Imports {
			imp, err := strconv.Unquote(impSpec.Path.Value)
			if err != nil {
				t.Errorf("%s: unquote import %s: %v", p, impSpec.Path.Value, err)
				continue
			}

			// Rule 1: CGO (import "C") and GLFW/GL bindings are restricted to internal/platform (doc 07 §3, §11).
			if imp == "C" || strings.HasPrefix(imp, "github.com/go-gl/glfw") || strings.HasPrefix(imp, "github.com/go-gl/gl/") {
				if layer != "internal/platform" {
					t.Errorf("%s (%s): forbidden CGO/platform dependency %q (only internal/platform may import it)", pkgRel, filepath.Base(p), imp)
				}
				continue
			}

			// Rule 2: internal/format/* external imports are restricted to stdlib + golang.org/x/text (doc 07 §3).
			if layer == "internal/format" && !strings.HasPrefix(imp, modulePrefix) {
				if !isStdlib(imp) && !strings.HasPrefix(imp, "golang.org/x/text/") {
					t.Errorf("%s (%s): format/* may only import stdlib and golang.org/x/text, got %q", pkgRel, filepath.Base(p), imp)
				}
				continue
			}

			// Rule 3: internal/rules and internal/engine/rng are pure stdlib leaves.
			if (layer == "internal/rules" || layer == "internal/engine/rng") && !isStdlib(imp) {
				t.Errorf("%s (%s): leaf package may only import stdlib, got %q", pkgRel, filepath.Base(p), imp)
				continue
			}

			// Rule 4: Internal module dependency rules.
			if !strings.HasPrefix(imp, modulePrefix) {
				continue
			}
			targetRel := strings.TrimPrefix(imp, modulePrefix)
			targetLayer, ok := classifyLayer(targetRel)
			if !ok {
				t.Errorf("%s (%s): imports unknown internal package %q", pkgRel, filepath.Base(p), targetRel)
				continue
			}

			// Same-package / same-layer subpackage imports are allowed EXCEPT within
			// internal/format (each codec family is independent) and internal/engine/rng.
			if targetRel == pkgRel {
				continue
			}
			if targetLayer == layer && layer != "internal/format" && layer != "internal/engine/rng" {
				continue
			}

			permitted := false
			for _, allow := range allowedInternal[layer] {
				if matchesLayer(targetRel, allow) {
					permitted = true
					break
				}
			}
			if !permitted {
				t.Errorf("%s (%s): forbidden import %q (layer %q may not import %q; see docs/07-go-architecture.md §3)",
					pkgRel, filepath.Base(p), imp, layer, targetLayer)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checkedFiles == 0 {
		t.Fatal("import rule check inspected 0 Go files")
	}
	t.Logf("verified import rules across %d Go files", checkedFiles)
}
