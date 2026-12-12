package rendering

// Selection indicators, translucent actors and the sector decoration fade
// (i39 2.2, 2.6, 2.7; i30c Gap 3 and Gap 10).

// SelectionModel is the indicator model of the placer 0x52B970, chosen by
// the unit type's body shape (type+0x118): 4, 5, 6, 9 -> select2; 8, 11 ->
// select3; 10 -> select4; any other -> select. The file is
// model\<name>.SMO with the shared Slash_01 texture and the SMO loader's
// default material (no code writes its material, no pulse or scale).
func SelectionModel(bodyShape int) string {
	switch bodyShape {
	case 4, 5, 6, 9:
		return "select2"
	case 8, 11:
		return "select3"
	case 10:
		return "select4"
	}
	return "select"
}

// SelectionVisible is 0x519250(unit, show): the indicator (a child of the
// unit actor's root node, created hidden) is shown only while the RTS
// selection code shows it, never for body shapes 2 and 7 and never without
// a unit actor. Cut-scene start hides every indicator and cut-scene end
// shows them again through the same call (0x452BE0, i41 4), which the
// caller models by passing selected && !cutScene.
func SelectionVisible(bodyShape int, hasActor, shown bool) bool {
	if !hasActor || bodyShape == 2 || bodyShape == 7 {
		return false
	}
	return shown
}

// TranslucentAlpha is the body and attachment alpha of the translucent mode.
const TranslucentAlpha = 0x60

// TranslucentOn is 0x5AE590(actor, 1) for one material: RS 1, pass key 2,
// alpha-ref nibble forced to 0x100 (soft).
func TranslucentOn(m Material) Material {
	m.RS = RSAlphaLit
	m.Layer = PassTransparent
	m.Flags = m.Flags&^FlagAlphaRefMask | FlagSoftAlpha
	return m
}

// TranslucentOff is 0x5AE590(actor, 0) for the materials of one plane: RS
// and pass key are copied back from the model definition plane, index for
// index when the counts match, otherwise all from definition material 0.
// The flags are not restored: the soft alpha-ref nibble set by TranslucentOn
// stays for the rest of the actor's life (original behaviour).
func TranslucentOff(cur, def []Material) {
	if len(def) == 0 {
		return
	}
	for i := range cur {
		src := def[0]
		if len(cur) == len(def) {
			src = def[i]
		}
		cur[i].RS = src.RS
		cur[i].Layer = src.Layer
	}
}

// TranslucentColour returns the body colour (ARGB) of the translucent mode:
// alpha a when on (0x5AE590 writes TranslucentAlpha; the unit ghost event
// 0x48B460 then sets 0xAA, the UI preview 0x6BA4B0 0x00), opaque white when
// off. Attachment planes keep their RGB and get alpha 0x60 when on; their
// colour is not restored when off.
func TranslucentColour(on bool, a uint8) uint32 {
	if on {
		return uint32(a)<<24 | 0xFFFFFF
	}
	return 0xFFFFFFFF
}

// Sector decoration fade of 0x5F3FE0 / 0x5F41F0 (i30c Gap 10): the merged
// class 6 decoration plane and morph actor of a scene sector.
const (
	SectorFadeNear float32 = 1450.0 // 0x9D982C
	SectorFadeFar  float32 = 3072.0 // 0x9D9828
)

// SectorFade returns the draw decision for planar distance d (camera
// +0xA4/+0xA8 to the sector box centre): fully opaque up to 1450, alpha
// trunc(255 - (d - 1450) / 1622 * 255) with the alpha-ref nibble cleared up
// to 3072, not drawn beyond. Independent of fog and view distance.
func SectorFade(d float32, flags uint32) (alpha uint8, outFlags uint32, draw bool) {
	switch {
	case d <= SectorFadeNear:
		return 255, flags, true
	case d <= SectorFadeFar:
		a := 255.0 - float64(d-SectorFadeNear)/1622.0*255.0
		return uint8(ftol(a)), flags &^ FlagAlphaRefMask, true
	}
	return 0, flags, false
}
