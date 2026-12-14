package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"

	"joanofarc/internal/savecompat"
)

// runSaveDiff is `joa-tools savediff a.SAV b.SAV` (docs/09 §3.5, §7): both
// files are parsed with savecompat.ParseSAV and compared section by section
// and field by field (the typed section DTOs by field name, byte slices and
// arrays as runs of differing offsets). A section's Raw bytes are only
// summarised when the section has a typed DTO.
func runSaveDiff(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("savediff", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	maxDiffs := fs.Int("max", 40, "differences printed per section (0 = all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("usage: joa-tools savediff [-max N] a.SAV b.SAV")
	}
	var sav [2]*savecompat.SAVFile
	for i := range sav {
		b, err := os.ReadFile(fs.Arg(i))
		if err != nil {
			return err
		}
		if sav[i], err = savecompat.ParseSAV(b, savecompat.ParseOptions{}); err != nil {
			return fmt.Errorf("%s: %w", fs.Arg(i), err)
		}
	}
	n := diffSAV(sav[0], sav[1], *maxDiffs, stdout)
	if n > 0 {
		return fmt.Errorf("%d difference(s)", n)
	}
	fmt.Fprintln(stdout, "saves are identical")
	return nil
}

// diffSAV writes the differences of a and b and returns their count.
func diffSAV(a, b *savecompat.SAVFile, maxDiffs int, w io.Writer) int {
	total := 0
	report := func(title string, diffs []string) {
		if len(diffs) == 0 {
			return
		}
		total += len(diffs)
		fmt.Fprintf(w, "%s: %d difference(s)\n", title, len(diffs))
		for i, d := range diffs {
			if maxDiffs > 0 && i == maxDiffs {
				fmt.Fprintf(w, "  ... %d more\n", len(diffs)-maxDiffs)
				break
			}
			fmt.Fprintf(w, "  %s\n", d)
		}
	}
	var hd []string
	diffValue("Header", reflect.ValueOf(a.Header), reflect.ValueOf(b.Header), &hd)
	report("header", hd)
	for i := range a.Sections {
		sa, sb := reflect.ValueOf(a.Sections[i]), reflect.ValueOf(b.Sections[i])
		typed := false
		var d []string
		for f := 0; f < sa.NumField(); f++ {
			name := sa.Type().Field(f).Name
			if name == "Raw" || name == "Number" {
				continue
			}
			if fa := sa.Field(f); fa.Kind() == reflect.Pointer && (!fa.IsNil() || !sb.Field(f).IsNil()) {
				typed = true
			}
			diffValue(name, sa.Field(f), sb.Field(f), &d)
		}
		ra, rb := a.Sections[i].Raw, b.Sections[i].Raw
		if typed {
			if !reflect.DeepEqual(ra, rb) && len(d) == 0 {
				d = append(d, fmt.Sprintf("Raw differs (%d vs %d bytes) with equal typed fields", len(ra), len(rb)))
			}
		} else {
			diffBytes("Raw", ra, rb, &d)
		}
		report(fmt.Sprintf("section %d", i+1), d)
	}
	return total
}

// diffValue appends the differences of a and b under path.
func diffValue(path string, a, b reflect.Value, out *[]string) {
	if !a.IsValid() || !b.IsValid() {
		if a.IsValid() != b.IsValid() {
			*out = append(*out, path+": present in one save only")
		}
		return
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			if a.IsNil() != b.IsNil() {
				*out = append(*out, fmt.Sprintf("%s: %s vs %s", path, nilOr(a), nilOr(b)))
			}
			return
		}
		diffValue(path, a.Elem(), b.Elem(), out)
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			if !a.Type().Field(i).IsExported() {
				continue
			}
			diffValue(path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i), out)
		}
	case reflect.Slice, reflect.Array:
		if a.Type().Elem().Kind() == reflect.Uint8 {
			diffBytes(path, bytesOf(a), bytesOf(b), out)
			return
		}
		if a.Len() != b.Len() {
			*out = append(*out, fmt.Sprintf("%s: length %d vs %d", path, a.Len(), b.Len()))
		}
		for i := 0; i < min(a.Len(), b.Len()); i++ {
			diffValue(fmt.Sprintf("%s[%d]", path, i), a.Index(i), b.Index(i), out)
		}
	case reflect.Map:
		keys := map[string]reflect.Value{}
		for _, k := range append(a.MapKeys(), b.MapKeys()...) {
			keys[fmt.Sprint(k.Interface())] = k
		}
		for _, ks := range sortedStrings(keys) {
			k := keys[ks]
			diffValue(fmt.Sprintf("%s[%s]", path, ks), a.MapIndex(k), b.MapIndex(k), out)
		}
	default:
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			*out = append(*out, fmt.Sprintf("%s: %v -> %v", path, a.Interface(), b.Interface()))
		}
	}
}

func nilOr(v reflect.Value) string {
	if v.IsNil() {
		return "absent"
	}
	return "present"
}

func bytesOf(v reflect.Value) []byte {
	if v.Kind() == reflect.Slice {
		return v.Bytes()
	}
	b := make([]byte, v.Len())
	reflect.Copy(reflect.ValueOf(b), v)
	return b
}

// diffBytes reports runs of differing bytes as "path[0xOFF..0xEND]: a -> b"
// (at most 16 bytes shown per side) and a length difference.
func diffBytes(path string, a, b []byte, out *[]string) {
	if len(a) != len(b) {
		*out = append(*out, fmt.Sprintf("%s: length %d vs %d", path, len(a), len(b)))
	}
	n := min(len(a), len(b))
	for i := 0; i < n; {
		if a[i] == b[i] {
			i++
			continue
		}
		j := i
		for j < n && a[j] != b[j] {
			j++
		}
		show := func(x []byte) string {
			if len(x) > 16 {
				return fmt.Sprintf("% x ...", x[:16])
			}
			return fmt.Sprintf("% x", x)
		}
		*out = append(*out, fmt.Sprintf("%s[0x%X..0x%X]: %s -> %s", path, i, j-1, show(a[i:j]), show(b[i:j])))
		i = j
	}
}

func sortedStrings[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
