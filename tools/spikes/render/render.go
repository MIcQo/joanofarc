// Package render validates Phase 5 rendering data formats (src/docs/06-rendering-pipeline.md):
// ps.1.x bytecode (.pso), NVLink fragment objects (.nvo), and the lighting files .day / .lgt / .sca.
package render

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"
)

// Instr is one decoded pixel-shader instruction (opcode name + raw operand count).
type Instr struct {
	Op   string
	Args int
}

var psOps = map[uint32]struct {
	name string
	n    int
}{0: {"nop", 0}, 1: {"mov", 2}, 2: {"add", 3}, 3: {"sub", 3}, 4: {"mad", 4}, 5: {"mul", 3}, 8: {"dp3", 3}, 9: {"dp4", 3},
	0x12: {"lrp", 4}, 0x40: {"texcoord", 1}, 0x41: {"texkill", 1}, 0x42: {"tex", 1}, 0x50: {"cnd", 4}, 0x51: {"def", 5}}

// ParsePSO decodes D3D8 ps.1.x bytecode: version token 0xFFFF01xx, instructions, end token 0x0000FFFF.
func ParsePSO(b []byte) (major, minor int, ins []Instr, err error) {
	if len(b)%4 != 0 || len(b) < 8 {
		return 0, 0, nil, fmt.Errorf("size %d", len(b))
	}
	w := make([]uint32, len(b)/4)
	for i := range w {
		w[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	if w[0]>>16 != 0xFFFF {
		return 0, 0, nil, fmt.Errorf("not a pixel shader (version %#x)", w[0])
	}
	major, minor = int(w[0]>>8&0xff), int(w[0]&0xff)
	for i := 1; i < len(w); {
		if w[i] == 0xFFFF {
			if i != len(w)-1 {
				return major, minor, ins, fmt.Errorf("data after end token")
			}
			return major, minor, ins, nil
		}
		op, ok := psOps[w[i]&0xffff]
		if !ok {
			return major, minor, ins, fmt.Errorf("unknown opcode %#x at token %d", w[i]&0xffff, i)
		}
		ins = append(ins, Instr{op.name, op.n})
		i += 1 + op.n
	}
	return major, minor, ins, fmt.Errorf("no end token")
}

var reName = regexp.MustCompile(`NVFN([A-Za-z0-9_]+)`)

// ParseNVO checks the NVFO magic and lists the fragment names (NVFN…) in an NVLink object.
func ParseNVO(b []byte) ([]string, error) {
	if !bytes.HasPrefix(b, []byte("NVFO")) {
		return nil, fmt.Errorf("missing NVFO magic")
	}
	var out []string
	for _, m := range reName.FindAllSubmatch(b, -1) {
		out = append(out, string(m[1]))
	}
	return out, nil
}

// KV splits a "Key : value" text into ordered pairs (Windows-1252 bytes kept as-is).
func KV(b []byte) [][2]string {
	var out [][2]string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := sc.Text()
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue
		}
		out = append(out, [2]string{strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])})
	}
	return out
}

// Stages returns the StageName values in order of appearance.
func Stages(kv [][2]string) []string {
	var s []string
	for _, p := range kv {
		if p[0] == "StageName" {
			s = append(s, p[1])
		}
	}
	return s
}
