package sav

import (
	"os"
	"path/filepath"
	"testing"

	"joaspikes/internal/testdata"
)

func TestSectionSizes(t *testing.T) {
	if os.Getenv("DIAG") == "" {
		t.Skip("diagnostic; set DIAG=1")
	}
	for _, p := range testdata.Glob(t, ".sav") {
		f, err := Parse(testdata.Read(t, p))
		if err != nil {
			t.Fatal(err)
		}
		line := filepath.Base(p) + ":"
		for i, s := range f.Sections {
			typed := s.Recs != nil || s.Array != nil || s.Units != nil || s.Nations != nil || s.Items != nil || s.Facilities != nil
			mark := " "
			if !typed {
				mark = "*"
			}
			line += " " + mark + itoa(i+1) + "=" + itoa(len(s.Raw))
		}
		t.Log(line)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
