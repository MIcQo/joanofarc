# i59 - overhead HP bar size and orientation

Scope: the life-bar billboard made by `0x520270`, the billboard object `0x635260`/`0x635760`, and the per-frame update `0x4FB320` (driver `0x43B890`).

**Headline: the 16 x 2 passed at creation is overwritten every frame.**
- `0x4FB320` rescales the bar so that its size is constant on screen: width = 0.24 x depth / near, height = 0.06 x depth / near.
- That is a 4:1 aspect, the same as LifeBarre.dds (128 x 32).
- With near = 4.0 and fovY = 45 deg, the bar is about 0.0543 of the viewport width and 0.0181 of its height (at 800 x 600, about 43 x 11 px), at every distance up to the 1000-unit cut-off.
- The 16 x 2 creation size is only seen before the first update.

## Q1. Meaning of `0x635260` params 4 and 5

**ANSWER.**
- Param 4 is the full width and param 5 is the full height, in world units, of the unit quad.
  - The quad's vertices are at +-0.5, so the scales are full extents, not half extents.
- Param 4 is stored at `+0x15` and becomes matrix `_22`, the scale of local y. Local y maps to camera right, so it is horizontal.
- Param 5 is stored at `+0x19` and becomes `_33`, the scale of local z. Local z maps to camera up, so it is vertical.
- At creation the life bar is 16 wide and 2 tall. However, `0x4FB320` overwrites both values every frame (Q2), so the frame that is actually drawn is 0.24*k wide and 0.06*k tall, with k = depth / near.

**CONFIDENCE.** [C] for storage, the matrix slots and the creation pushes. [S] that `matrix_multiply(A, B)` is A = A x B (row vectors, so the scale is applied before the rotation). The rotation-accumulation use in `0x60bd00` supports this.

**EVIDENCE.**
- Creation call site, raw disassembly `0x5204F1`/`0x5204F6`: `push 0x40000000` (2.0), then `push 0x41800000` (16.0). The last push is the first stack argument after x, y, z, so param 4 = 16.0 and param 5 = 2.0.
- `0x635260`:
  - `+9/+0xD/+0x11` = x, y, z.
  - `+0x15` = param 4, `+0x19` = param 5.
  - `+0x1D` = type (param 8).
  - `+0x1F` = offset toward the camera; `+0x23/+0x27/+0x2B` = camera-axis offsets.
- Unit quad written by `0x635260`, 4 vertices with stride 0x18 (x, y, z, packed dword, u, v). For type 0:
  - (0, -0.5, +0.5) with uv (0, 0);
  - (0, -0.5, -0.5) with uv (0, 1);
  - (0, +0.5, +0.5) with uv (1, 0);
  - (0, +0.5, -0.5) with uv (1, 1).
  - Indices are 0,1,2 and 2,1,3.
  - Type 1 uses x = -+0.5 and z = 0 (a ground plane) instead.
- Transform `0x635760`, called from the scene driver `0x5EBAC0`, the glow decals `0x486D10`, thunder `0x68C440` and `0x42A1F0`:
  - Node matrix = identity.
  - Switch on type, raw disassembly `0x6358F5..0x63591D`:
    - types 0, 2, 3: `[0x14] = +0x15` (that is `_22`) and `[0x28] = +0x19` (`_33`);
    - type 1: `[0x00] = +0x19` (`_11`) and `[0x14] = +0x15` (`_22`).
  - Then node = S x R x T(pos).
- For type 0, R is built from the camera world matrix C (`0x60EF80` returns camera `+0x58`, which is camera-to-world because the view matrix at `+0xEE` = inverse of it, see `0x6141A0`):
  - R.row0 = -C.row2, so local x = -camera forward (the quad faces the camera);
  - R.row1 = C.row0, so local y = camera right;
  - R.row2 = -C.row1, so local z = camera up.
- Camera local axes come from the base matrix in `0x60BD00`: rows (0,-1,0), (0,0,-1), (1,0,0). So camera local x = world -y (right when facing +x, z up), local y = world down, and local z = forward. -C.row1 is therefore world up at zero roll.

## Q2. Constant world size, or rescaled per frame?

**ANSWER.**
- The size is rescaled every frame to be constant on screen.
  - `0x4FB320` computes k = |bar - eye| / |X - eye|, where X is the point where the segment eye -> bar crosses the camera's frustum plane 0, which is the near plane.
  - For any bar in front of the camera, k = depth / near.
- It then sets:
  - height `+0x19` = (float)(k x 0.06);
  - width `+0x15` = (float)(k x 0.24).
- Over-size override: if |bar - eye| > 1000.0 and not RTS (`DAT_00A5B9F8 != 4`), both are set to 0.01 (0x3C23D70A), which makes the bar effectively invisible. They are also set to 0.01 when the unit's type class `+2 == 0` and label `+0x52 == 1`.
- On screen, in NDC:
  - height = 0.06 x yScale / near;
  - width = 0.24 x xScale / near;
  - where yScale = cot(fovY / 2) and xScale = yScale / aspect.
- With near 4.0 and fovY 45 deg (yScale 2.4142136):
  - height = 0.0362 NDC = 1.81 % of the viewport height;
  - width = 0.1449 / aspect NDC; at 4:3 this is 5.43 % of the viewport width.
  - At 800 x 600 that is about 43.5 x 10.9 px. The pixel aspect is exactly 4:1 at any window aspect.
- `0x5221C0` (rebuild) does not write the size: the only callers of the setters `0x635D80` and `0x635DB0` are `0x4FB320`, the name label (`0x520E80`, `0x5215F0`) and the workshop bar (`0x46BA20`, `0x46C540`).

**CONFIDENCE.** [C] for the constants, the order, the 1000 cut-off and the 0.01 hide. [C] that plane 0 is the near plane. [S] that the reference point is exactly the render eye: it is rebuilt from the same camera pose (`0xA48CCC`) as pivot - dist x dir, which is how `0x60BD00` builds the eye. This is effectively exact.

**EVIDENCE (raw disassembly `0x4FB975..0x4FBC5E`).**
- `0x6140A0` on view `[0xA48CCC]` copies the pose into `-0x50..`: pivot at `-0x4C..-0x44`, h_dir `-0x40`, v_dir `-0x3C`, dist `-0x34`. The eye is then:
  - eye.z = pivot.z + sin(v) x dist;
  - eye.x = pivot.x - cos(h) x cos(v) x dist;
  - eye.y = pivot.y - sin(h) x cos(v) x dist.
- `0x617150(0, &plane)` on the same view returns plane 0 (`+0x326`). In `0x616460` that plane is built from frustum corners 0, 1 and 2, which all lie at camera-local z = `+0x44` (near). FACTS: the mission near plane is 4.0.
- `0x60E590(&t, {eye, bar}, plane)` gives the segment/plane parameter t = (-d - n.eye) / (n.(bar - eye)). Then X = eye + t(bar - eye).
- d1 = length(bar - eye) at `-0x9C`; d2 = length(X - eye) at `-0xA0`.
- `fld d1; fdiv d2; fmul qword [0x9D0A70]` (double 0.06, bytes `3FAEB851EB851EB8`), then call `0x4082B0`, which is `0x635DB0` and sets `+0x19`, the height.
- `fld d1; fdiv d2; fmul qword [0x9D0A60]` (double 0.24, bytes `3FCEB851EB851EB8`), then call `0x409E3A`, which is `0x635D80` and sets `+0x15`, the width.
- `fld d1; fcomp [0x9CF778]` (1000.0); if greater and not RTS, `push 0x3C23D70A` (0.01) to both setters.

## Q3. Which axis is horizontal; is the fill geometry consistent?

**ANSWER.**
- Unit-quad local y is horizontal (camera right). Local z is vertical (camera up; +z is the top, where v = 0). Local x is the quad normal, pointing toward the camera.
- The i58 fill offsets are consistent with this:
  - y gets the left inset (+0.046875) and the right inset (-0.171875);
  - z gets the top inset (0.5 -> 0.3125) and the bottom (-0.5 -> -0.03125).
  - The HP lerp is on y, and u is the horizontal texture coordinate.
- In LifeBarre pixels (128 x 32), the fill window is x 6..106 (100 px) and y 6..17 (top-down).
- The fill texture (bar_english/bar_french, 64 x 8) is sampled over u 0..0.78125 (50 px) and v 0..0.625 (5 px).

**CONFIDENCE.** [C] for the vertex data and the axis mapping. [S] for the screen left/right sense, which assumes the port's world-to-screen handedness matches the original's (camera right = world -y at yaw 0).

## Go spec

```
// per frame, for each visible bar (after the gates in i58 Q3)
eye   := camera eye (same pose as the render view)
d     := |anchor - eye|
depth := dot(anchor - eye, camForward)        // == d * (near / |X-eye|) in the original
k     := depth / near                         // near = 4.0 in missions
w, h  := 0.24*k, 0.06*k                       // world units, full extents
if d > 1000 && !RTS { w, h = 0.01, 0.01 }      // effectively hidden (or skip drawing)
if typeClass==0 && label52==1 { w, h = 0.01, 0.01 }
// quad (camera-facing, spherical billboard: full camera rotation, including pitch)
corner(y, z) = anchor + camRight*(y*w) + camUp*(z*h)   // y, z in unit space [-0.5, 0.5]
frame: y,z in +-0.5, uv (y+0.5, 0.5-z)
fill : y in [-0.453125, -0.453125 + 0.78125*hp/max], z in [-0.03125, 0.3125],
       u in [0, 0.78125*hp/max], v in [0, 0.625] (top = z 0.3125 -> v 0)
```

- Equivalent screen-space form: the bar is 0.24/near x xScale NDC wide and 0.06/near x yScale NDC tall, centred on the projected anchor, with depth equal to the anchor's depth (the Z test still applies, RS 6).
- Current Go difference: it uses a fixed 16 x 2 world quad. That is 8:1 and shrinks with distance. Replace it with the per-frame w, h above.
- The name label (`0x5215F0`) and the workshop bar (`0x46C540`) call the same setters per frame. They are probably screen-constant too, but this was not checked here.
- Conflict note: this corrects i58 Q3 / the h7 row "16x2 world units". 16 x 2 is only the creation value.
