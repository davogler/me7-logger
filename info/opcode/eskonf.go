package opcode

import (
	"encoding/binary"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"go.nyet.org/me7-logger/needle"
)

// ESKONFSig is the dispatcher needle. The words at At and Next are near
// addresses; Next is At's word plus Delta. Each table record holds Pairs
// handlers and then the Trailer word. Empty is one or more empty-handler
// stubs (E108 mid-40, E004 on 07K). Path matches a handler that returns a
// fault path; PathAt is the path word.
type ESKONFSig struct {
	Pattern string       `yaml:"pattern"`
	At      int          `yaml:"at"`
	Next    int          `yaml:"next"`
	Delta   int          `yaml:"delta"`
	Pairs   int          `yaml:"pairs"`
	Stride  int          `yaml:"stride"`
	Trailer uint16       `yaml:"trailer"`
	Empty   eskonfEmpty  `yaml:"empty"`
	Path    string       `yaml:"path"`
	PathAt  int          `yaml:"pathAt"`
	Values  string       `yaml:"values"`
	Also    ESKONFArm    `yaml:"also"`
	Names   []ESKONFName `yaml:"names"`
}

// eskonfEmpty is one or more empty-handler stubs (string or list).
type eskonfEmpty []string

func (e *eskonfEmpty) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*e = []string{n.Value}
		return nil
	case yaml.SequenceNode:
		var ss []string
		if err := n.Decode(&ss); err != nil {
			return err
		}
		*e = ss
		return nil
	default:
		return fmt.Errorf("empty wants a string or list")
	}
}

// ESKONFArm is one dispatcher needle. At and Next are the near-address words.
type ESKONFArm struct {
	Pattern string `yaml:"pattern"`
	At      int    `yaml:"at"`
	Next    int    `yaml:"next"`
}

// ESKONFName is one handler needle. The slot that points at a matching
// handler gets Name. A later needle is not tried after one hits.
type ESKONFName struct {
	Name    string `yaml:"name"`
	Pattern string `yaml:"pattern"`
}

// ESKONFSlot is one 2-bit descriptor. Pair 0 is bits 1:0 and pair 3 is bits 7:6.
// Path is the fault path a diagnosed handler returns. Null is the shared
// empty handler. Name is the handler needle that matched, empty when none did.
type ESKONFSlot struct {
	Byte int
	Pair int
	Path uint16
	Null bool
	Name string
}

// ParseESKONF reads the dispatcher needle.
func ParseESKONF(b []byte) (ESKONFSig, error) {
	var s ESKONFSig
	if err := yaml.Unmarshal(b, &s); err != nil {
		return ESKONFSig{}, err
	}
	if s.Pattern == "" || len(s.Empty) == 0 || s.Path == "" || s.Values == "" || len(s.Names) == 0 || s.Pairs < 1 || s.Stride != s.Pairs*4+2 || s.At < 0 || s.Next < s.At+2 || (s.Also.Pattern != "" && s.Also.Next < s.Also.At+2) {
		return ESKONFSig{}, fmt.Errorf("eskonf needle")
	}
	for _, p := range s.Empty {
		if p == "" {
			return ESKONFSig{}, fmt.Errorf("eskonf needle")
		}
	}
	for _, n := range s.Names {
		if n.Name == "" || n.Pattern == "" {
			return ESKONFSig{}, fmt.Errorf("eskonf needle")
		}
	}
	return s, nil
}

func (s ESKONFSig) arms() []ESKONFArm {
	out := []ESKONFArm{{Pattern: s.Pattern, At: s.At, Next: s.Next}}
	if s.Also.Pattern != "" {
		out = append(out, s.Also)
	}
	return out
}

// ESKONFRows is the handler table length. Each record is one row of the
// map. Zero means the needle did not find a table.
func ESKONFRows(img []byte, dpp [4]uint16, sig ESKONFSig) int {
	if sig.Pairs < 1 {
		return 0
	}
	n := len(ESKONFSlots(img, dpp, sig))
	if n == 0 {
		return 0
	}
	return n / sig.Pairs
}

// ESKONFSlots reads the handler table the dispatcher needle points at.
// Every copy of every needle has to name the same table. The result is nil
// when no needle hits or the copies disagree.
func ESKONFSlots(img []byte, dpp [4]uint16, sig ESKONFSig) []ESKONFSlot {
	var tab uint32
	var saw bool
	for _, arm := range sig.arms() {
		pat, mask, err := needle.Compile(arm.Pattern)
		if err != nil || arm.Next+2 > len(pat) {
			return nil
		}
		for _, hit := range needle.Hits(img, pat, mask, 0, len(img), 0) {
			base := near(img, dpp, hit+arm.At)
			if base == 0 || near(img, dpp, hit+arm.Next) != base+uint32(sig.Delta) {
				return nil
			}
			if !saw {
				tab = base
				saw = true
			} else if tab != base {
				return nil
			}
		}
	}
	if !saw {
		return nil
	}
	nulls, nullLen, err := compileEmpty(sig.Empty)
	if err != nil {
		return nil
	}
	pathPat, pathMask, err := needle.Compile(sig.Path)
	if err != nil || sig.PathAt < 0 || sig.PathAt+2 > len(pathPat) {
		return nil
	}
	var names []compiledName
	for _, n := range sig.Names {
		pat, mask, err := needle.Compile(n.Pattern)
		if err != nil {
			return nil
		}
		names = append(names, compiledName{n.Name, pat, mask})
	}
	off := int(tab - FlashBase)
	type got struct {
		s   ESKONFSlot
		ptr uint32
	}
	var slots []got
	used := map[uint32]int{}
	for rec := 0; off+sig.Stride <= len(img); rec++ {
		raw := img[off : off+sig.Stride]
		ok := binary.LittleEndian.Uint16(raw[sig.Pairs*4:]) == sig.Trailer
		if !ok && !liveTail(img, raw, sig.Pairs, nulls, nullLen, used) {
			break
		}
		for pair := 0; pair < sig.Pairs; pair++ {
			ptr := binary.LittleEndian.Uint32(raw[pair*4:])
			slots = append(slots, got{s: ESKONFSlot{Byte: rec, Pair: pair}, ptr: ptr})
			if ptr != 0 {
				used[ptr]++
			}
		}
		if !ok {
			break
		}
		off += sig.Stride
	}
	out := make([]ESKONFSlot, len(slots))
	for i, g := range slots {
		out[i] = g.s
		body := handler(img, g.ptr, nullLen)
		// Unique E004 stubs (07K) and the shared E108 stub (mid-40) are both empty.
		if g.ptr == 0 || isEmpty(body, nulls) {
			out[i].Null = true
			continue
		}
		if p, ok := pathOfHandler(img, g.ptr, pathPat, pathMask, sig.PathAt); ok && p != 0 {
			out[i].Path = p
		}
		out[i].Name = nameOfHandler(img, g.ptr, names)
	}
	return out
}

func compileEmpty(pats []string) (nulls [][]byte, n int, err error) {
	for i, p := range pats {
		pat, _, err := needle.Compile(p)
		if err != nil {
			return nil, 0, err
		}
		if i == 0 {
			n = len(pat)
		} else if len(pat) != n {
			return nil, 0, fmt.Errorf("eskonf empty length")
		}
		nulls = append(nulls, pat)
	}
	return nulls, n, nil
}

func isEmpty(body []byte, nulls [][]byte) bool {
	for _, p := range nulls {
		if len(body) == len(p) && match(body, p, nil) {
			return true
		}
	}
	return false
}

type compiledName struct {
	name string
	pat  []byte
	mask []byte
}

// liveTail is the record after the last trailer of 2, when one of its
// handlers is not the shared empty stub. That byte is still dispatched.
func liveTail(img, raw []byte, pairs int, nulls [][]byte, nullLen int, used map[uint32]int) bool {
	for pair := 0; pair < pairs; pair++ {
		ptr := binary.LittleEndian.Uint32(raw[pair*4:])
		if ptr == 0 || used[ptr] > 1 {
			continue
		}
		if isEmpty(handler(img, ptr, nullLen), nulls) {
			continue
		}
		return true
	}
	return false
}

// ESKONFComment lists every table byte. A line is bits 7:6, 5:4, 3:2, 1:0.
// A named handler is its token. A null/empty handler (skip, bitpair 11) is
// XX. Any other unnamed handler is ??. Cells are space-padded so columns
// align. No named handler leaves the comment empty.
func ESKONFComment(slots []ESKONFSlot, sig ESKONFSig) string {
	type slot struct {
		name string
		null bool
		ok   bool
	}
	by := map[[2]int]slot{}
	maxB, named := -1, 0
	for _, s := range slots {
		if s.Byte > maxB {
			maxB = s.Byte
		}
		if s.Name != "" {
			named++
		}
		by[[2]int{s.Byte, s.Pair}] = slot{s.Name, s.Null, true}
	}
	if named == 0 || sig.Pairs < 1 {
		return ""
	}
	type row struct {
		n     int
		cells []string
	}
	var rows []row
	width := make([]int, sig.Pairs)
	for n := 0; n <= maxB; n++ {
		cells := make([]string, sig.Pairs)
		for pair := 0; pair < sig.Pairs; pair++ {
			s := by[[2]int{n, pair}]
			cell := "XX"
			switch {
			case s.name != "":
				cell = s.name
			case s.ok && !s.null:
				cell = "??"
			}
			i := sig.Pairs - 1 - pair
			cells[i] = cell
			if len(cell) > width[i] {
				width[i] = len(cell)
			}
		}
		rows = append(rows, row{n, cells})
	}
	bw := len(fmt.Sprint(maxB))
	var b strings.Builder
	b.WriteString(sig.Values)
	for _, r := range rows {
		for i := 0; i+1 < len(r.cells); i++ {
			r.cells[i] = fmt.Sprintf("%-*s", width[i], r.cells[i])
		}
		fmt.Fprintf(&b, "\nByte%-*d %s", bw, r.n, strings.Join(r.cells, " "))
	}
	return b.String()
}

func near(img []byte, dpp [4]uint16, off int) uint32 {
	if off < 0 || off+2 > len(img) || off%2 != 0 {
		return 0
	}
	mem := binary.LittleEndian.Uint16(img[off : off+2])
	return Physical(dpp, mem, ExtpPage(img, off))
}

func handler(img []byte, addr uint32, n int) []byte {
	if addr < FlashBase || n < 1 {
		return nil
	}
	off := int(addr - FlashBase)
	if off < 0 || off+n > len(img) {
		return nil
	}
	return img[off : off+n]
}

func nameOfHandler(img []byte, addr uint32, names []compiledName) string {
	off, end := handlerSpan(img, addr)
	if off < 0 {
		return ""
	}
	for _, n := range names {
		if len(needle.Hits(img, n.pat, n.mask, off, end, 1)) > 0 {
			return n.name
		}
	}
	return ""
}

// handlerSpan is the handler body, from its first byte through the RETS,
// and at most 0x100 bytes when the return is further out.
func handlerSpan(img []byte, addr uint32) (int, int) {
	if addr < FlashBase {
		return -1, 0
	}
	off := int(addr - FlashBase)
	if off < 0 || off >= len(img) {
		return -1, 0
	}
	end := off + 0x100
	if end > len(img) {
		end = len(img)
	}
	for i := off; i+1 < end; i += 2 {
		if img[i] == 0xDB && img[i+1] == 0x00 {
			return off, i + 2
		}
	}
	return off, end
}

func pathOfHandler(img []byte, addr uint32, pat, mask []byte, at int) (uint16, bool) {
	off, end := handlerSpan(img, addr)
	if off < 0 {
		return 0, false
	}
	hits := needle.Hits(img, pat, mask, off, end, 0)
	if len(hits) == 0 {
		return 0, false
	}
	h := hits[len(hits)-1]
	if h+at+2 > len(img) {
		return 0, false
	}
	return binary.LittleEndian.Uint16(img[h+at:]), true
}

func match(b, pat, mask []byte) bool {
	if len(b) != len(pat) {
		return false
	}
	for i := range pat {
		m := byte(0xFF)
		if mask != nil {
			m = mask[i]
		}
		if b[i]&m != pat[i]&m {
			return false
		}
	}
	return true
}
