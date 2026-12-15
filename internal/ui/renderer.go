package ui

import (
	"strings"

	"joanofarc/internal/rendering"
)

// Renderer feeds expanded draw lists into the shared 2D batch. Atlas textures
// are uploaded on first use and freed on Close. The batch is flushed by the
// scene after the 3D passes, so UI always draws over the world.
type Renderer struct {
	scene  *rendering.Scene
	assets Assets
	tex    map[string]*rendering.Texture2D
	// Missing collects resources that could not be resolved (once each), for
	// logging and tests.
	Missing map[string]bool
}

// NewRenderer creates a renderer bound to a scene and an asset source.
func NewRenderer(scene *rendering.Scene, a Assets) *Renderer {
	return &Renderer{scene: scene, assets: a, tex: map[string]*rendering.Texture2D{}, Missing: map[string]bool{}}
}

// Draw queues the list into the scene's UI batch.
func (r *Renderer) Draw(l *DrawList) {
	quads, missing := l.Expand(r.assets)
	for _, m := range missing {
		r.Missing[m] = true
	}
	r.DrawQuads(quads)
}

// MarkUnderlay ends the first 2-D pass of the frame: what is queued so far
// draws before the scene's sub views, the rest over them
// (rendering.Batch2D.MarkUnderlay).
func (r *Renderer) MarkUnderlay() {
	if r != nil && r.scene != nil && r.scene.UI2D != nil {
		r.scene.UI2D.MarkUnderlay()
	}
}

// DrawQuads queues pre-expanded quads.
func (r *Renderer) DrawQuads(quads []Quad) {
	batch := r.scene.UI2D
	for _, q := range quads {
		tint := [4]float32{float32(q.Color.R) / 255, float32(q.Color.G) / 255, float32(q.Color.B) / 255, float32(q.Color.A) / 255}
		if q.Atlas == "" {
			batch.DrawRect(float32(q.X), float32(q.Y), float32(q.W), float32(q.H), tint)
			continue
		}
		t := r.texture(q.Atlas)
		if t == nil {
			continue
		}
		if q.FlipX {
			t.DrawRegionFlipX(batch, float32(q.X), float32(q.Y), float32(q.W), float32(q.H), q.SX1, q.SY1, q.SX2, q.SY2, tint)
			continue
		}
		t.DrawRegion(batch, float32(q.X), float32(q.Y), float32(q.W), float32(q.H), q.SX1, q.SY1, q.SX2, q.SY2, q.Rot, tint)
	}
}

func (r *Renderer) texture(name string) *rendering.Texture2D {
	key := strings.ToLower(name)
	if t, ok := r.tex[key]; ok {
		return t
	}
	img, err := atlasImage(r.assets, name)
	if err != nil {
		r.Missing["atlas "+name] = true
		r.tex[key] = nil
		return nil
	}
	t := rendering.NewTexture2D(r.scene, img)
	r.tex[key] = t
	return t
}

// Close frees every uploaded atlas.
func (r *Renderer) Close() {
	for k, t := range r.tex {
		t.Close()
		delete(r.tex, k)
	}
}
