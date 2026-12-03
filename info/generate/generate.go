// Package generate turns a flash image and the config YAML into .ecu records
// and calibration maps. It does not open a serial port. Map addresses come
// from calls to the interpolation needles. Those calls do not carry the Bosch name.
package generate

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"go.nyet.org/me7-logger/config"
	"go.nyet.org/me7-logger/ecu"
	"go.nyet.org/me7-logger/ident"
	"go.nyet.org/me7-logger/info/connect"
	"go.nyet.org/me7-logger/info/interp"
	"go.nyet.org/me7-logger/info/opcode"
	"go.nyet.org/me7-logger/mapfile"
	"go.nyet.org/me7-logger/needle"
	"go.nyet.org/me7-logger/record"
)

// Options selects the image and the definition files in this repo.
type Options struct {
	Image     []byte
	ImageName string
	CorePath  string
	NamesPath string
	MeasPath  string
	MapPath   string
	AliasPath string
	// Clock is 20, 24, 32, or 40. 0 uses the default in config/units.yaml.
	Clock int
	// Scale is auto, on, or off.
	Scale string
	// Connect overrides the value chosen from the slow-init needle.
	Connect string
	// UserDir is an optional directory of overlay YAML. Empty means no overlay.
	UserDir string
}

// Result is the generated definition. File is never nil.
// Maps are written to XDF and are not .ecu rows.
type Result struct {
	File      *ecu.File
	Maps      []record.Map
	ScaleNote string
	MapNote   string
	StubNote  string
	Needles   []needle.Needle
	// LayoutID is the Bosch SW number or EPK used for mapsig selection.
	LayoutID string
	// Layout is the layout block from layouts.yaml; empty when unknown.
	Layout string
	// MapShards are the mapsigs.d filenames SelectMapSigs loaded.
	MapShards []string
}

// Generate runs the needle consumer and the opcode walk.
// A romsys family loads its skeleton shard instead of the VAG set.
// Interpolation still locates maps. Callers write Result.File and
// Result.Maps only when the error is nil.
func Generate(opt Options) (*Result, error) {
	fam, shard, err := config.RomFamily(opt.Image)
	if err != nil {
		return nil, err
	}
	defer needle.Bind(opt.Image)()
	names, err := config.LoadNames(opt.NamesPath)
	if err != nil {
		return nil, err
	}
	measures, err := config.LoadMeasures(opt.MeasPath, opt.NamesPath, opt.UserDir)
	if err != nil {
		return nil, err
	}
	ns, err := config.LoadNeedles(opt.CorePath, opt.UserDir)
	if err != nil {
		return nil, err
	}
	scales, err := config.LoadScales(opt.MeasPath, opt.NamesPath, opt.UserDir)
	if err != nil {
		return nil, err
	}
	tab, mapNote, err := loadMap(opt.MapPath, scales)
	if err != nil {
		return nil, err
	}
	aliases, err := loadAlias(opt.AliasPath)
	if err != nil {
		return nil, err
	}
	calls, err := config.LoadMaps("", opt.UserDir)
	if err != nil {
		return nil, err
	}
	dpp, _, dppOK := opcode.FindDPP(opt.Image)
	if !dppOK {
		dpp = opcode.StandardDPP
	}
	res := &Result{
		MapNote: mapNote,
		Needles: ns,
		File: &ecu.File{
			Version:   "1.20",
			LogSpeed:  56000,
			ImageName: opt.ImageName,
			ImageSize: len(opt.Image),
			MapName:   names.MapName,
			ID:        ident.Find(opt.Image),
		},
	}
	emitted := map[seenRow]int{}
	policy := connect.Policy{
		Key1: names.Connect.Key1, Key2: names.Connect.Key2,
		Prefer: names.Connect.Prefer, Fallback: names.Connect.Fallback,
		Fast: names.Connect.Fast,
	}
	var cases []opcode.Case
	for _, n := range ns {
		labels := n.Labels(opt.Image)
		if n.Name == names.Connect.SlowNeedle {
			// Multi-hit tables (e.g. layout 25E) still Choose from any valid row.
			for _, off := range labels {
				if entries := connect.ParseTable(opt.Image, off); entries != nil {
					c, ok, dbl := connect.Assess(entries, policy)
					res.File.DoubleSlow = res.File.DoubleSlow || dbl
					if ok {
						res.File.Connect = c
						break
					}
				}
			}
		}
		if n.Name == names.Connect.FastNeedle && len(labels) == 1 {
			off := labels[0]
			if off >= 0 && off < len(opt.Image) {
				if b, ok := connect.FastTarget(opt.Image[off], names.Connect.Fast); ok {
					res.File.Fast = b
				}
			}
		}
		if n.Name == names.Connect.SessionNeedle && len(labels) > 0 && names.Connect.Session != 0 {
			// Development-session arm present: ME7Logger uses 0x86 for $23 RAM read.
			res.File.Session = names.Connect.Session
		}
		for _, label := range labels {
			if opcode.IsSubSelector(opt.Image, label) {
				cases = append(cases, opcode.WalkSubSelector(opt.Image, label, opcode.FlashBase, dpp)...)
				continue
			}
			if !opcode.IsSelector(opt.Image, label, names.Selector) {
				continue
			}
			entries := opcode.SelectorTable(opt.Image, label, opcode.FlashBase, dpp, names.Selector)
			if len(entries) == 0 {
				entries = []opcode.SelectorEntry{{Off: label}}
			}
			for _, e := range entries {
				cases = append(cases, opcode.WalkSelector(opt.Image, e.Off, opcode.FlashBase, dpp, e.Index, names.Selector, names.SelectorEnd, e.Finish)...)
			}
		}
	}
	// A measurement needle's mem operand sits inside a case and takes that
	// case's result type, bitmask, and address. The name and the scale stay
	// on the measurement. The catalog still names every case no needle joined.
	joined := map[int]struct{}{}
	for _, m := range measures {
		if m.Needle == nil {
			continue
		}
		n := m.Needle
		labels := n.Labels(opt.Image)
		var addr uint32
		if m.Bit {
			if len(labels) != 1 || labels[0] < 0 || labels[0]+1 >= len(opt.Image) {
				continue
			}
			var ok bool
			addr, ok = opcode.BitWord(opt.Image[labels[0]], opt.Image[labels[0]+1])
			if !ok {
				continue
			}
		} else {
			joinedHere := false
			for _, label := range labels {
				idx, c, ok := joinCase(cases, joined, opt.Image, label, dpp)
				if !ok {
					continue
				}
				joined[idx] = struct{}{}
				joinedHere = true
				addItem(&res.File.Items, emitted, joinedItem(m, aliases, c))
			}
			if joinedHere || len(labels) != 1 || labels[0]+2 > len(opt.Image) {
				continue
			}
			mem := binary.LittleEndian.Uint16(opt.Image[labels[0] : labels[0]+2])
			addr = opcode.Physical(dpp, mem, opcode.ExtpPage(opt.Image, labels[0]))
		}
		sz := m.Size
		if sz == 0 {
			sz = config.DefaultSize
		}
		addItem(&res.File.Items, emitted, ramItem(m.Name, pickAlias(m.Alias, aliases, m.Name), addr, sz, m.Bitmask, m.Unit, m.Comment, m.Signed, m.Inverse, m.A, m.B, false, 0))
	}
	for i, c := range cases {
		if _, ok := joined[i]; ok {
			continue
		}
		if c.Name != "" {
			if it, ok := namedItem(tab, aliases, c); ok {
				addItem(&res.File.Items, emitted, it)
			}
			continue
		}
		if c.Size == 0 {
			continue
		}
		for _, v := range catalogRows(tab, c) {
			sz := v.Size
			if sz == 0 {
				sz = c.Size
			}
			if sz == 0 {
				sz = 1
			}
			mask := c.Bitmask
			if !c.Keyed && mask == 0 {
				mask = v.Bitmask
			}
			addItem(&res.File.Items, emitted, ramItem(v.Name, aliases[v.Name], c.Addr, sz, mask, v.Unit, v.Comment, v.Signed, v.Inverse, v.A, v.B, c.Guessed || c.Addr == 0, c.ResultType))
		}
	}
	// A name already stored is kept. Its address is what a later pattern embeds.
	known := map[string]uint32{}
	for _, it := range res.File.Items {
		if _, ok := known[it.Name]; !ok {
			known[it.Name] = it.Addr
		}
	}
	keep := func(hits []opcode.Named) {
		for _, h := range hits {
			if _, ok := known[h.Name]; !ok {
				known[h.Name] = h.Addr
			}
			v, ok := varByName(tab, h.Name)
			if !ok {
				continue
			}
			addItem(&res.File.Items, emitted, ramItem(v.Name, aliases[v.Name], h.Addr, h.Size, 0, v.Unit, v.Comment, v.Signed, v.Inverse, v.A, v.B, false, v.ResultType))
		}
	}
	keep(opcode.Signatures(opt.Image, dpp, known))
	sigBody, err := config.Read("", config.SigFile)
	if err != nil {
		return nil, err
	}
	var sel config.MapSigSelection
	if shard != "" {
		sel, err = config.SelectRomSigs(fam, shard)
	} else {
		sel, err = config.SelectMapSigs(config.LayoutID(opt.Image))
	}
	if err != nil {
		return nil, err
	}
	res.LayoutID = sel.LayoutID
	res.Layout = sel.Block
	res.MapShards = sel.Shards
	sigs, err := opcode.ParseSigs(append([][]byte{sigBody}, sel.Parts...)...)
	if err != nil {
		return nil, err
	}
	eskBody, err := config.Read("", config.ESKONFFile)
	if err != nil {
		return nil, err
	}
	esk, err := opcode.ParseESKONF(eskBody)
	if err != nil {
		return nil, err
	}
	sigs.ESKONF = esk
	keep(opcode.ApplySigs(opt.Image, dpp, known, sigs))
	locatedMaps := interp.Locate(opt.Image, ns, dpp, calls)
	res.Maps = mergeMaps(opt.Image, dpp, locatedMaps, opcode.MapHits(opt.Image, dpp, sigs, known))
	applyCallTables(opt.Image, res.Maps, calls, opcode.TableAddrs(opt.Image, sigs.Maps))
	if n := len(locatedMaps); n > 0 {
		note := fmt.Sprintf("%d calibration maps located from interpolation calls", n)
		if n == 1 {
			note = "1 calibration map located from interpolation calls"
		}
		if res.MapNote != "" {
			res.MapNote += "; " + note
		} else {
			res.MapNote = note
		}
	}
	res.StubNote = stubNote(measures)
	if opt.Connect != "" {
		res.File.Connect = opt.Connect
	}
	clock := opt.Clock
	if clock == 0 {
		clock = names.Clock.DefaultMHz
	}
	factor := names.Clock.Factors[clock]
	ecu.ApplyClock(res.File.Items, clock, names.Clock.Injection, names.Clock.KRKTE, factor)
	mode, err := ecu.ParseScale(opt.Scale)
	if err != nil {
		return nil, err
	}
	part := strings.TrimSpace(res.File.ID.PartNumber)
	consts := pressureConsts(opt.Image, res.Maps, part, names.Scale.Ambient, names.Scale.Units, scales)
	apply, note := ecu.Decide5120(mode, consts, names.Scale.Ambient, names.Scale.Low, names.Scale.High)
	res.ScaleNote = note
	if apply {
		ecu.ScaleMbar(res.File.Items, names.Scale.Units)
	}
	sort.Slice(res.File.Items, func(i, j int) bool {
		return res.File.Items[i].Name < res.File.Items[j].Name
	})
	return res, nil
}

// joinCase reports the case whose address is the mem operand at label and
// whose body contains that label. A hit outside every case is not a join.
func joinCase(cases []opcode.Case, joined map[int]struct{}, img []byte, label int, dpp [4]uint16) (int, opcode.Case, bool) {
	if label < 0 || label+2 > len(img) {
		return 0, opcode.Case{}, false
	}
	mem := binary.LittleEndian.Uint16(img[label : label+2])
	addr := opcode.Physical(dpp, mem, opcode.ExtpPage(img, label))
	if addr == 0 {
		return 0, opcode.Case{}, false
	}
	for i, c := range cases {
		if _, ok := joined[i]; ok {
			continue
		}
		if c.Addr != addr || c.Size == 0 || c.End <= c.Off {
			continue
		}
		if label < c.Off || label >= c.End {
			continue
		}
		return i, c, true
	}
	return 0, opcode.Case{}, false
}

type seenRow struct {
	name string
	addr uint32
	size int
	mask uint16
}

func addItem(dst *[]record.Item, seen map[seenRow]int, it record.Item) {
	key := seenRow{it.Name, it.Addr, it.Size, it.Bitmask}
	// Some images list the same bit three times. Further copies are not rows.
	if seen[key] >= 3 {
		return
	}
	seen[key]++
	*dst = append(*dst, it)
}

func pickAlias(own string, aliases map[string]string, name string) string {
	if own != "" {
		return own
	}
	return aliases[name]
}

func ramItem(name, alias string, addr uint32, size int, mask uint16, unit, comment string, signed, inverse bool, a, b float64, guessed bool, rt int) record.Item {
	return record.Item{
		Name: name, Alias: alias, Addr: addr, Size: size, Bitmask: mask,
		Unit: unit, Comment: comment, Signed: signed, Inverse: inverse,
		A: a, B: b, Guessed: guessed, ResultType: rt,
	}
}

// joinedItem takes the name and scale from the measurement and the result
// type, bitmask, address, and width from the case.
func joinedItem(m config.Measure, aliases map[string]string, c opcode.Case) record.Item {
	sz := c.Size
	if sz == 0 {
		sz = m.Size
	}
	if sz == 0 {
		sz = config.DefaultSize
	}
	return ramItem(m.Name, pickAlias(m.Alias, aliases, m.Name), c.Addr, sz, c.Bitmask, m.Unit, m.Comment, m.Signed, m.Inverse, m.A, m.B, c.Guessed || c.Addr == 0, c.ResultType)
}

// namedItem is a variable the template names itself (rkaz_w, rkat_w).
// The scale comes from the catalog row of that name. The address does not.
func namedItem(tab mapfile.Table, aliases map[string]string, c opcode.Case) (record.Item, bool) {
	if c.Addr == 0 || c.Size == 0 {
		return record.Item{}, false
	}
	v, ok := varByName(tab, c.Name)
	sz := c.Size
	if ok && v.Size != 0 {
		sz = v.Size
	}
	it := ramItem(c.Name, aliases[c.Name], c.Addr, sz, c.Bitmask, "", "", false, false, 0, 0, false, c.ResultType)
	if ok {
		it.Unit = v.Unit
		it.Signed = v.Signed
		it.Inverse = v.Inverse
		it.A = v.A
		it.B = v.B
		it.Comment = v.Comment
	}
	return it, true
}

func varByName(tab mapfile.Table, name string) (mapfile.Var, bool) {
	v, ok := tab.ByName[name]
	return v, ok
}

// catalogRows is the map entry for this case. A value row stands alone.
// A bit is emitted only when the case extracted that mask, or when the
// result type has a single bit row and the case named the bit. Other bit
// rows stay on their own result types. Mode 0x10 names the row by the bit
// index and does not fall through to the value row.
func catalogRows(tab mapfile.Table, c opcode.Case) []mapfile.Var {
	if c.Keyed {
		if v, ok := tab.Lookup(c.ResultType, c.Key); ok {
			return []mapfile.Var{v}
		}
		return nil
	}
	if c.Bitmask != 0 {
		if v, ok := tab.Lookup(c.ResultType, c.Bitmask); ok {
			return []mapfile.Var{v}
		}
	}
	rows := tab.Rows(c.ResultType)
	var bits []mapfile.Var
	for _, v := range rows {
		if v.Bitmask == 0 {
			return []mapfile.Var{v}
		}
		bits = append(bits, v)
	}
	if c.Bitmask != 0 && len(bits) == 1 {
		return bits
	}
	return nil
}

func loadMap(path string, scales map[mapfile.ScaleKey]mapfile.Scale) (mapfile.Table, string, error) {
	if path == "" || path == config.Path("ME7_MAP", config.MapDir) {
		tab, err := config.LoadCatalog("", scales)
		return tab, "", err
	}
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return mapfile.Table{ByRT: map[int]map[uint16]mapfile.Var{}}, "map file not found: " + path, nil
		}
		return mapfile.Table{}, "", err
	}
	if st.IsDir() {
		tab, err := config.LoadCatalog(path, scales)
		return tab, "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return mapfile.Table{}, "", err
	}
	tab, err := mapfile.Parse(b, path, scales, nil)
	return tab, "", err
}

func loadAlias(path string) (map[string]string, error) {
	if path == "" || path == config.Path("ME7_ALIAS", config.AliasFile) {
		b, err := config.Read(path, config.AliasFile)
		if err != nil {
			return nil, err
		}
		return mapfile.ParseAliases(b)
	}
	a, err := mapfile.Aliases(path)
	if err == nil {
		return a, nil
	}
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	return nil, err
}

// applyCallTables fills a row the call left unset from the axis-point table
// that caller row names. A row the call already stored stays. The table count
// has to match the row count on that caller.
func applyCallTables(img []byte, maps []record.Map, calls []record.Call, tabs map[string]uint32) {
	want := map[string]record.Call{}
	for _, c := range calls {
		if c.YTable != "" {
			want[c.Name] = c
		}
	}
	for i := range maps {
		c, ok := want[maps[i].Name]
		if !ok || maps[i].Y != nil {
			continue
		}
		addr, ok := tabs[c.YTable]
		if !ok {
			continue
		}
		y, ok := interp.AxisPoints(img, addr, c.YBits)
		if !ok || y.Count != c.Rows {
			continue
		}
		maps[i].Rows = y.Count
		maps[i].Y = &y
	}
}

// fillPacked copies axes onto the caller map of this name when that map is the
// same body. An axis the caller already stored stays.
func fillPacked(img []byte, dpp [4]uint16, maps []record.Map, h opcode.MapHit) {
	for i := range maps {
		if maps[i].Name != h.Name || maps[i].Addr != h.Addr {
			continue
		}
		if maps[i].Pattern == "" {
			maps[i].Pattern = h.Pattern
		}
		if maps[i].X != nil && maps[i].Y != nil {
			return
		}
		keptX, keptY := maps[i].X, maps[i].Y
		applyAxes(img, dpp, h, &maps[i])
		if keptX != nil {
			maps[i].X = keptX
			maps[i].Cols = keptX.Count
		}
		if keptY != nil {
			maps[i].Y = keptY
			maps[i].Rows = keptY.Count
		}
		return
	}
}

func applyAxes(img []byte, dpp [4]uint16, h opcode.MapHit, m *record.Map) {
	readAxes(img, dpp, h, m)
	if h.Bits != 0 {
		m.Bits = h.Bits
	}
	if h.YOrd && m.Y == nil {
		m.Rows, m.Y = h.Rows, &record.Axis{Count: h.Rows}
	}
}

func readAxes(img []byte, dpp [4]uint16, h opcode.MapHit, m *record.Map) {
	if h.XRam != 0 || h.YRam != 0 {
		if h.XRam != 0 {
			if x, ok := interp.RamAxis(img, dpp, h.XRam, h.XBits); ok && (h.Cols == 0 || x.Count == h.Cols) {
				m.Cols = x.Count
				m.X = &x
			}
		}
		if h.YRam != 0 {
			if y, ok := interp.RamAxis(img, dpp, h.YRam, h.YBits); ok && (h.Rows == 0 || y.Count == h.Rows) {
				m.Rows = y.Count
				m.Y = &y
			}
		}
		return
	}
	if h.XTab != 0 || h.YTab != 0 {
		if h.XTab != 0 {
			if x, ok := interp.AxisPoints(img, h.XTab, h.XBits); ok && (h.Cols == 0 || x.Count == h.Cols) {
				m.Cols = x.Count
				m.X = &x
			}
		}
		if h.YTab != 0 {
			if y, ok := interp.AxisPoints(img, h.YTab, h.YBits); ok && (h.Rows == 0 || y.Count == h.Rows) {
				m.Rows = y.Count
				m.Y = &y
			}
		}
		if m.X != nil || m.Y != nil {
			return
		}
	}
	if h.Cols > 0 {
		rows, cols, x, y, ok := interp.Shaped(img, h.Addr, h.Rows, h.Cols, h.YBits, h.XBits)
		if ok {
			m.Rows = rows
			m.Cols = cols
			m.X = &x
			if y.Addr != 0 {
				m.Y = &y
			}
			return
		}
		if h.Plain {
			m.Rows = h.Rows
			m.Cols = h.Cols
		}
		return
	}
	if h.Header == 0 {
		return
	}
	if rows, cols, x, y, ok := interp.Packed(img, h.Header, h.Addr); ok {
		m.Rows = rows
		m.Cols = cols
		m.X = &x
		m.Y = &y
	}
}

// mergeMaps keeps a caller-slot name when both locators found it.
// A pattern or an anchor supplies a name the caller list does not have.
// An unnamed call to that body takes the name. An axis the hit does not
// decode stays the one the call stored.
// A packed header in front of that body fills the row and column counts.
// A hit that decodes no axes on a body another name holds with axes is
// that map seen from another call, and is dropped.
func mergeMaps(img []byte, dpp [4]uint16, maps []record.Map, hits []opcode.MapHit) []record.Map {
	have := map[string]struct{}{}
	for _, m := range maps {
		if m.Name != "" {
			have[m.Name] = struct{}{}
		}
	}
	for _, h := range hits {
		if h.Name == "" {
			continue
		}
		if _, ok := have[h.Name]; ok {
			fillPacked(img, dpp, maps, h)
			continue
		}
		m := record.Map{Name: h.Name, Addr: h.Addr, Pattern: h.Pattern}
		applyAxes(img, dpp, h, &m)
		if m.X == nil && m.Y == nil && slices.ContainsFunc(maps, func(o record.Map) bool {
			return o.Name != "" && o.Addr == h.Addr && (o.X != nil || o.Y != nil)
		}) {
			continue
		}
		have[h.Name] = struct{}{}
		if i := unnamedAt(maps, h.Addr); i >= 0 {
			if m.X != nil || m.Y != nil {
				if m.X == nil && maps[i].X != nil {
					m.X = maps[i].X
					m.Cols = maps[i].Cols
				}
				if m.Y == nil && maps[i].Y != nil {
					m.Y = maps[i].Y
					m.Rows = maps[i].Rows
				}
				maps[i] = m
			} else {
				maps[i].Name = h.Name
				maps[i].Pattern = h.Pattern
			}
			continue
		}
		maps = append(maps, m)
	}
	sort.Slice(maps, func(i, j int) bool { return maps[i].Addr < maps[j].Addr })
	return maps
}

func unnamedAt(maps []record.Map, addr uint32) int {
	for i, m := range maps {
		if m.Name == "" && m.Addr == addr {
			return i
		}
	}
	return -1
}

// pressureConsts reads each located ambient constant. A and B are the mbar
// conversion for its cell width. A body past the image is left out.
func pressureConsts(img []byte, maps []record.Map, part string, ambient map[string]bool, units []string, scales map[mapfile.ScaleKey]mapfile.Scale) []ecu.Const {
	seen := map[string]struct{}{}
	var out []ecu.Const
	for _, m := range maps {
		if m.Addr == 0 || !ambient[m.Name] {
			continue
		}
		if _, ok := seen[m.Name]; ok {
			continue
		}
		bits := m.Bits
		if bits != 8 && bits != 16 {
			if cell, ok := config.Storage(m.Name, part); ok {
				bits = cell.Bits
			}
		}
		n := bits / 8
		if n != 1 && n != 2 {
			continue
		}
		off := int(opcode.FileOffset(m.Addr))
		if off < 0 || off+n > len(img) {
			continue
		}
		seen[m.Name] = struct{}{}
		raw := uint16(img[off])
		if n == 2 {
			raw = binary.LittleEndian.Uint16(img[off:])
		}
		a, b := 1.0, 0.0
		for _, u := range units {
			sc, ok := scales[mapfile.ScaleKey{Size: n, Unit: u}]
			if !ok {
				continue
			}
			if sc.SetA {
				a = sc.A
			}
			if sc.SetB {
				b = sc.B
			}
			break
		}
		out = append(out, ecu.Const{Name: m.Name, Raw: raw, A: a, B: b})
	}
	return out
}

func stubNote(ms []config.Measure) string {
	n := 0
	for _, m := range ms {
		if m.Stub {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d measurement stubs not written; add needle_hex on the measurement in config/user", n)
}

// WriteECU writes the characteristics file.
func WriteECU(path string, f *ecu.File) error {
	if f == nil {
		return fmt.Errorf("no ecu")
	}
	return os.WriteFile(path, f.Bytes(), 0o644)
}
