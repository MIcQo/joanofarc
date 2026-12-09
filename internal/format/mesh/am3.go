package mesh

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// AM3Bone is one skeleton bone.
type AM3Bone struct {
	Name     string
	RawName  [50]byte // the name field as stored (bytes after the NUL are kept for exact output)
	Children []int32
}

// AM3 is a decoded skeleton (doc 04 §6.3): 3ds Max Biped names, children
// always listed after their parent (topological order).
type AM3 struct {
	Bones []AM3Bone
	// Parents[i] is the parent bone of bone i, or -1 for a root.
	Parents  []int
	Trailing int
}

// ParseAM3 decodes a .AM3 skeleton: i32 nBones; bone[nBones]{i32 index;
// char name[50]; i32 nChildren; i32 child[nChildren]}.
func ParseAM3(b []byte) (*AM3, error) {
	r := &reader{b: b}
	n, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("mesh/am3: %w", err)
	}
	if n < 0 || n > 1024 || r.need(int(n)*58) != nil {
		return nil, fmt.Errorf("mesh/am3 (doc 04 §6.3): invalid bone count %d", n)
	}
	s := &AM3{Bones: make([]AM3Bone, n), Parents: make([]int, n)}
	for i := range s.Parents {
		s.Parents[i] = -1
	}
	for i := range s.Bones {
		idx, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/am3 bone %d: %w", i, err)
		}
		if int(idx) != i {
			return nil, fmt.Errorf("mesh/am3: bone %d has index %d", i, idx)
		}
		raw, err := r.bytes(50)
		if err != nil {
			return nil, fmt.Errorf("mesh/am3 bone %d name: %w", i, err)
		}
		bn := &s.Bones[i]
		copy(bn.RawName[:], raw)
		bn.Name = cString(raw)
		nc, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("mesh/am3 bone %d: %w", i, err)
		}
		if nc < 0 || nc > 64 {
			return nil, fmt.Errorf("mesh/am3 bone %d: nChildren=%d", i, nc)
		}
		if err := r.need(4 * int(nc)); err != nil {
			return nil, fmt.Errorf("mesh/am3 bone %d children: %w", i, err)
		}
		bn.Children = make([]int32, nc)
		for c := range bn.Children {
			ch, _ := r.i32()
			if int(ch) <= i || ch >= n {
				return nil, fmt.Errorf("mesh/am3 bone %d: child %d out of order (doc 04 §6.3)", i, ch)
			}
			if s.Parents[ch] != -1 {
				return nil, fmt.Errorf("mesh/am3 bone %d: child %d already has parent %d", i, ch, s.Parents[ch])
			}
			s.Parents[ch] = i
			bn.Children[c] = ch
		}
	}
	s.Trailing = len(b) - r.p
	return s, nil
}

// MarshalAM3 encodes s as a .AM3 skeleton. Bones without a RawName get their
// Name NUL-padded.
func MarshalAM3(s *AM3) ([]byte, error) {
	var buf bytes.Buffer
	w := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	w(int32(len(s.Bones)))
	for i, bn := range s.Bones {
		w(int32(i))
		w(nameField50(bn.RawName, bn.Name))
		w(int32(len(bn.Children)))
		w(bn.Children)
	}
	return buf.Bytes(), nil
}

func cString(raw []byte) string {
	if j := bytes.IndexByte(raw, 0); j >= 0 {
		raw = raw[:j]
	}
	return string(raw)
}

// nameField50 returns raw when it still spells name, else name NUL-padded.
func nameField50(raw [50]byte, name string) [50]byte {
	if raw != ([50]byte{}) && cString(raw[:]) == name {
		return raw
	}
	var out [50]byte
	copy(out[:], name)
	return out
}

// nameField20 is nameField50 for the 20-byte texture name fields.
func nameField20(raw [20]byte, name string) [20]byte {
	if raw != ([20]byte{}) && cString(raw[:]) == name {
		return raw
	}
	var out [20]byte
	copy(out[:], name)
	return out
}
