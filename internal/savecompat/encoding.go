package savecompat

import (
	"golang.org/x/text/encoding/charmap"
)

// DecodeCP1252 decodes Windows-1252 bytes (strings in .SAV, CONFIG.DAT).
func DecodeCP1252(b []byte) string {
	out, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(out)
}

// EncodeCP1252 encodes s as Windows-1252; unmappable runes become '?'.
func EncodeCP1252(s string) []byte {
	var out []byte
	for _, r := range s {
		if b, ok := charmap.Windows1252.EncodeRune(r); ok {
			out = append(out, b)
		} else {
			out = append(out, '?')
		}
	}
	return out
}
