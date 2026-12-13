package engine

import (
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/savecompat"
)

// Input options of CONFIG.DAT (options object 0xA57FB8, h1 0.2, h5 2.4) in
// the play session:
//
//   - +0x6B input method (DAT_00A58023): the control scheme. The reset
//     0x42DE70 at mission start passes it to the scheme switch 0x42E040; the
//     options apply 0x73CA80 (from 0x73D830 on Esc and on a click) switches
//     live. Raw 0 = keyboard (K), 1 = gamepad (J), 3 = keyboard and mouse
//     (FPS); 1 falls back to 0 without a joystick (*DAT_00A51806 == 0).
//   - +0x6F mouse sensitivity (DAT_00A58027): copied into ctl+0xE1 by
//     0x432250 (clamp [-1,1]) from the option menu constructor 0x7435E0, built
//     at start-up by the interface init 0x46F3A0, and from the apply 0x745B10.
//   - +0x73 invert mouse (DAT_00A5802B): read by the look 0x431790 each poll.
//
// +0x74 (riding mode) and +0x76 (riding camera angle) feed the mounted mouse
// look 0x43F000 and the mounted turn clamp 0x43DAB0, which the port does not
// have yet; they are not applied here.

// schemeFromConfig maps CONFIG +0x6B to a scheme. ok is false for a value the
// options page never writes (only 0, 1 and 3 exist, 0x73CA80).
func schemeFromConfig(v int32) (s input.Scheme, ok bool) {
	switch v {
	case 0:
		return input.SchemeK, true
	case 1:
		return input.SchemeJ, true
	case 3:
		return input.SchemeFPS, true
	}
	return input.SchemeFPS, false
}

// configSchemeNumber is the inverse of schemeFromConfig: the scheme's CONFIG
// +0x6B / controller value (K 0, J 1, FPS 3).
func configSchemeNumber(s input.Scheme) int32 {
	switch s {
	case input.SchemeK:
		return 0
	case input.SchemeJ:
		return 1
	}
	return 3
}

// setScheme switches the session's control scheme (0x42E040): the sampler
// and the follow camera's K/J behaviour (forced pitch, Shift centring). The
// camera pose is not reset on a live switch [H: 0x42E040 only queues the
// switch through ctl+0x81; the pose handling of the deferred switch was not
// traced].
func (ps *playSession) setScheme(s input.Scheme) {
	ps.scheme = s
	ps.sampler.Scheme = s
	ps.cam.ForcePitch = s != input.SchemeFPS
	ps.cam.ShiftCentre = s != input.SchemeFPS
}

// applyLookOptions copies the mouse sensitivity (+0x6F, clamped by the
// accessor as 0x432250 does) and the invert option (+0x73) into the sampler.
func (ps *playSession) applyLookOptions(c *savecompat.ConfigDat) {
	ps.sampler.Sens = c.MouseSensitivity()
	ps.sampler.InvertPitch = c.InvertMouse()
}

// applyInputOptions is the options apply 0x73CA80 / 0x745B10 for a running
// session: a changed input method switches the scheme, and the look options
// are copied. A scheme forced on the command line or in joa.toml stays.
func (ps *playSession) applyInputOptions(c *savecompat.ConfigDat) {
	if c == nil {
		return
	}
	ps.applyLookOptions(c)
	if !ps.schemeFromCfg {
		return
	}
	if s, ok := schemeFromConfig(c.InputMethod()); ok && s != ps.scheme {
		ps.setScheme(s)
		ps.padCheck = s == input.SchemeJ
	}
}

// joypadFallback is the no-joystick test of 0x42DE70 / 0x42E040 for a J
// scheme taken from CONFIG.DAT: the first poll after the scheme was set
// tells whether a joystick is present; without one the scheme falls back to
// K (and CONFIG +0x6B to 0) [H: the original tests the DirectInput device
// count at the reset; the port learns it from the first poll].
func (ps *playSession) joypadFallback(in platform.InputSnapshot, c *savecompat.ConfigDat) {
	if !ps.padCheck {
		return
	}
	ps.padCheck = false
	if ps.scheme == input.SchemeJ && !in.Pad.Present {
		ps.setScheme(input.SchemeK)
		if c != nil {
			c.Raw[savecompat.ConfigOffInputMethod] = 0
			c.Raw[savecompat.ConfigOffInputMethod+1] = 0
			c.Raw[savecompat.ConfigOffInputMethod+2] = 0
			c.Raw[savecompat.ConfigOffInputMethod+3] = 0
		}
	}
}
