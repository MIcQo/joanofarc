package script

// endCut is 0x6CC6A0 without the camera flag.
func (w *WorldState) endCut(now int64, wipe bool) bool { return w.endCutCam(now, false, wipe) }
