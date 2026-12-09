package savecompat

import "fmt"

// Default (English) t_interf.txr formats, section AUTOSAVE ids 80/81. Real
// callers should read the formats from Resource\t_interf.txr so localisations
// work (g6 Q3.8).
const (
	DefaultAutoSaveNameFmt = "Mission%1d-AutoSave"
	DefaultAutoSaveDescFmt = "Mission %1d Auto Save"
)

// SaveDir is the save directory prefix stored in the slot path (slot+3).
const SaveDir = `SAVE\`

// AutoSaveFileName returns "Mission<N>-AutoSave.SAV" using nameFmt
// (AUTOSAVE|1); empty nameFmt selects the default.
func AutoSaveFileName(nameFmt string, mission int) string {
	if nameFmt == "" {
		nameFmt = DefaultAutoSaveNameFmt
	}
	return fmt.Sprintf(nameFmt, mission) + ".SAV"
}

// AutoSaveDescription returns the header description using descFmt (AUTOSAVE|2).
func AutoSaveDescription(descFmt string, mission int) string {
	if descFmt == "" {
		descFmt = DefaultAutoSaveDescFmt
	}
	return fmt.Sprintf(descFmt, mission)
}

// ManualSaveFileName is "<base>%04d.SAV" (0x477770 with autoFlag=0).
func ManualSaveFileName(base string, n int) string {
	return fmt.Sprintf("%s%04d.SAV", base, n)
}

// NextManualSaveName returns the first unused NNNN in 0..9999; index 9999 is
// accepted even when it exists (overwrite), like the original.
func NextManualSaveName(base string, exists func(name string) bool) string {
	for n := 0; n < 9999; n++ {
		if name := ManualSaveFileName(base, n); !exists(name) {
			return name
		}
	}
	return ManualSaveFileName(base, 9999)
}

// AutoRotationSlots is the size of the _AUTO%03d.SAV rotation.
const AutoRotationSlots = 15

// AutoRotationFileName is "_AUTO%03d.SAV", i in 0..14.
// TODO(ghidra g6 Q3.8): the rotation writer 0x4779E0 has no callers (dead
// code); the picker (first missing slot, else oldest FILETIME) is not implemented.
func AutoRotationFileName(i int) string { return fmt.Sprintf("_AUTO%03d.SAV", i) }
