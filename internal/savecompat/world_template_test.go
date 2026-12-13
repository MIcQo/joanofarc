package savecompat

import (
	"fmt"
	"strings"
)

// worldTemplate is a test helper (moved from synth.go): the engine serves section 3 from
// SynthesizeWorldSection; round-trip tests serve it from the retail shadow.
// WorldTemplate serves section 3 from the shadow of a retail load. It refuses
// a world other than the one the shadow was read from: a retail load followed
// by a mission change must not silently write the old map.
func WorldTemplate(shadow *WorldArraySnapshot) WorldSource {
	return func(name string) (*WorldArraySnapshot, error) {
		if shadow == nil {
			return nil, ErrWorldSynthUnavailable
		}
		for i := range shadow.Slots {
			if sl := &shadow.Slots[i]; sl.Live {
				have := cstr(sl.Elem[6 : 6+0x20])
				if !strings.EqualFold(have, name) {
					return nil, fmt.Errorf("%w: template is world %q, the save is in %q", ErrWorldSynthUnavailable, have, name)
				}
				return shadow, nil
			}
		}
		return nil, ErrWorldSynthUnavailable
	}
}
