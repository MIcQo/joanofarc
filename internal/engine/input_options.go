package engine

import (
	"fmt"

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
//   - +0x73 invert mouse (DAT_00A5802B): read by the look 0x431790 each poll
//     and by the mounted look 0x43F000.
//   - +0x74 riding mode (DAT_00A5802C) and +0x76 riding camera angle
//     (DAT_00A5802E): read every frame by the scheme 3 mounted controller
//     (ride_fps.go); nothing to copy here.
//
// A fresh CONFIG.DAT, and an absent or wrong-sized one (0x45ADC0 falls back to
// the defaults 0x459E30, whose part 0x45A010 writes +0x6B = 3 and +0x76 =
// 90.0; +0x74 stays 0), holds +0x6B = 3: keyboard and mouse. The retail file
// carries the same bytes (+0x6B 3, +0x6F 0.0, +0x73 0, +0x74 0, +0x76 90.0).
//
// The -scheme flag and joa.toml [controls] scheme are port developer
// overrides with no counterpart in the original: a forced scheme replaces
// +0x6B for the session and the options page does not switch it.

// resolveScheme picks the session's scheme: a forced name (-scheme, then
// joa.toml) or CONFIG +0x6B (0x42DE70 -> 0x42E040). fromCfg reports the
// latter. A +0x6B value the options page never writes (2, 4 or more) keeps
// keyboard and mouse.
func resolveScheme(cli, toml string, cfg *savecompat.ConfigDat) (s input.Scheme, fromCfg bool, err error) {
	name := cli
	if name == "" {
		name = toml
	}
	if name != "" {
		var ok bool
		if s, ok = input.SchemeByName(name); !ok {
			return s, false, fmt.Errorf("engine: unknown control scheme %q (K, J or FPS)", name)
		}
		return s, false, nil
	}
	s = input.SchemeFPS
	if cfg != nil {
		s, _ = schemeFromConfig(cfg.InputMethod())
	}
	return s, true, nil
}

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
// camera pose is kept: 0x42E040 runs 0x42DF50(1) (the leave step; the K, J
// and FPS leave functions 0x4343C0, 0x432D10, 0x430460 are empty and the
// input flush 0x5959C0 only drains events) and queues the switch through
// ctl+0x81, which 0x42F700 completes on the next frame with the enter step
// 0x592BD0 (cursor re-centre through 0x4918D0); none of them writes a camera
// slot (0xA48CC0) or installs a pose (0x423F40). ctl+0xC4 is not touched
// either (0x42DF50(1) skips the forced dismount 0x43C500).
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
// 0x73CA80 writes CONFIG +0x6B and calls 0x42E040, which refuses the switch
// while the hero climbs (ctl+0xCD != 0); the stored value takes effect at the
// next mission reset. During RTS (ctl[4] == 4) 0x73CA80 writes the scheme RTS
// returns to (ctl[5], DAT_00A5B9FC), which is the port's ps.scheme while the
// RTS camera runs. The other refusals of 0x42E040 do not occur in the port: a
// switch never stays pending (ctl+0x81) and DAT_00A48CEF == 2 is the training
// mode no shipped scenario sets.
func (ps *playSession) applyInputOptions(c *savecompat.ConfigDat) {
	if c == nil {
		return
	}
	ps.applyLookOptions(c)
	if !ps.schemeFromCfg || ps.climbing() {
		return
	}
	if s, ok := schemeFromConfig(c.InputMethod()); ok && s != ps.scheme {
		ps.setScheme(s)
		ps.padCheck = s == input.SchemeJ
	}
}

// joypadFallback is the no-joystick test of the mission reset 0x42DE70: with
// +0x6B == 1 and no joystick (*DAT_00A51806 == 0, the DirectInput device
// count) it writes +0x6B = 0 and starts K (0x42E040(0, 0)); with a joystick
// J stays. The port's device count is PadState.Present of the platform poll,
// so the test runs on the first poll after the scheme became J; in the live
// loop that poll comes before the session's first tick (ModeFuncs.Input
// precedes Update), so no controller step runs in J first. The same test
// after a live options apply stands for the options page offering the
// Gamepad radio only with a joystick present (0x745B10, h5 2.4).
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
