package engine

import (
	"os"
	"testing"

	"joanofarc/internal/resources/vfs"
)

// The script VM's init pass must place Joan exactly where the literal-statement
// fallback finds her.
func TestVMStartMatchesLiteralStart(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"S1L1", "S3L1"} {
		p, h, ok := vmStart(fsys, name, "JOAN_OF_ARC")
		if !ok {
			t.Fatalf("%s: VM placed no Joan", name)
		}
		if p[0] == 0 && p[1] == 0 {
			t.Fatalf("%s: %v", name, p)
		}
		t.Logf("%s: %v heading %v", name, p, h)
	}
	p, h, _ := vmStart(fsys, "S1L1", "JOAN_OF_ARC")
	if p != [3]float32{15021, 12684, -45.375} || h != 115 {
		t.Fatalf("S1L1 start %v %v", p, h)
	}
	p, h, _ = vmStart(fsys, "S3L1", "JOAN_OF_ARC")
	if p[0] != 8951 || p[1] != 8697 || h != 260 {
		t.Fatalf("S3L1 start %v %v", p, h)
	}
}
