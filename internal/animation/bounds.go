package animation

import "math"

// Pose reach: a conservative bound on how far any bone of a library can sit
// from the model origin, so the renderer can frustum-cull an actor before it
// samples the pose (sampling is the costliest per-unit step of a frame).
//
// Parent-space libraries compose world = local * parent.world down the
// hierarchy, so |T_world(b)| <= |T_world(parent)| + |P_local(b)| * s(parent),
// where s is the largest linear scale of the parent chain. A rotation built
// from a quaternion of squared norm n has operator norm <= n + |1 - n| (1 for
// unit quaternions); interpolated keys stay within their end keys. Model-space
// libraries lerp their key matrices, so the largest key translation bounds the
// pose. Blends and the pinned-root shift are covered by Animator.Reach.

// reachSlack widens every bound against float rounding in the samplers.
const reachSlack = 1.02

// computeReach fills the reach bounds (EnableParentSpace, at load).
func (l *Library) computeReach() {
	l.reach, l.rootReach, l.maxScale, l.reachOK = 0, 0, 1, true
	n := len(l.Tracks)
	if n == 0 {
		return
	}
	if root, ok := l.Skeleton.BoneIndex("Bip01"); ok && root < n {
		l.rootReach = maxKeyTranslation(&l.Tracks[root])
	}
	if l.local == nil {
		for b := range l.Tracks {
			l.reach = max(l.reach, maxKeyTranslation(&l.Tracks[b]))
			for _, k := range l.Tracks[b].Keys {
				var f float32 // Frobenius norm >= operator norm
				for r := 0; r < 3; r++ {
					for c := 0; c < 3; c++ {
						f += float32(k[r][c] * k[r][c])
					}
				}
				l.maxScale = max(l.maxScale, float32(math.Sqrt(float64(f))))
			}
		}
		l.reach = float32(l.reach*reachSlack) + 1
		return
	}
	pos := make([]float32, len(l.local))   // bound on |T_world|
	scale := make([]float32, len(l.local)) // bound on the world linear scale
	parents := l.Skeleton.Parents
	for b, keys := range l.local {
		var p, s float32 = 0, 1
		for i := range keys {
			p = max(p, vecLen(keys[i].P))
			q := keys[i].Q
			nq := float32(q[0]*q[0]) + float32(q[1]*q[1]) + float32(q[2]*q[2]) + float32(q[3]*q[3])
			s = max(s, nq+float32(math.Abs(float64(1-nq))))
		}
		if len(keys) == 0 {
			p, s = 0, 1 // an empty track samples the identity key
		}
		if par := parents[b]; par >= 0 && par < b {
			pos[b] = pos[par] + float32(p*scale[par])
			scale[b] = s * scale[par]
		} else {
			pos[b], scale[b] = p, s
		}
		l.reach = max(l.reach, pos[b])
		l.maxScale = max(l.maxScale, scale[b])
	}
	l.reach = float32(l.reach*reachSlack) + 1
}

func maxKeyTranslation(tr *Track) float32 {
	var r float32
	for i := range tr.Keys {
		k := &tr.Keys[i]
		r = max(r, vecLen([3]float32{k[0][3], k[1][3], k[2][3]}))
	}
	return r
}

func vecLen(v [3]float32) float32 {
	return float32(math.Sqrt(float64(float32(v[0]*v[0]) + float32(v[1]*v[1]) + float32(v[2]*v[2]))))
}

// Reach bounds the distance of every bone of any pose of l from the model
// origin; ok is false when the library has no bound (built without
// NewLibrary).
func (l *Library) Reach() (r float32, ok bool) {
	if l == nil || !l.reachOK {
		return 0, false
	}
	return l.reach, true
}

// BoneScale bounds the linear scale of every posed bone matrix of l (1 for
// pure rotations).
func (l *Library) BoneScale() float32 {
	if l == nil || !l.reachOK {
		return 1
	}
	return l.maxScale * reachSlack
}

// Reach bounds how far from the model origin any bone of the current Pose can
// be, and the bone matrices' linear scale: the playing library's reach (plus
// the root travel a pinned clip removes), and while a cross-fade runs, the
// pose it fades from. ok is false when there is no bound (cull nothing).
func (a *Animator) Reach() (r, scale float32, ok bool) {
	if !a.playing {
		return a.fromReach, max(a.fromScale, 1), a.fromReachOK
	}
	r, ok = a.lib.Reach()
	if !ok {
		return 0, 0, false
	}
	scale = a.lib.BoneScale()
	if a.pinRoot {
		r += float32(2 * a.lib.rootReach * reachSlack)
	}
	if a.BlendWeight() < 1 {
		if !a.fromReachOK {
			return 0, 0, false
		}
		r, scale = max(r, a.fromReach), max(scale, a.fromScale)
	}
	return r, scale, true
}
