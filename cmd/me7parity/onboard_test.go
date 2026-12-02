package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.nyet.org/xdfkit/canon"
	"go.nyet.org/xdfkit/model"

	"go.nyet.org/me7-logger/info/parity"
)

func TestCanonDisplay(t *testing.T) {
	prev := &model.Model{Objects: []*model.Object{{
		ID: "ESKONF", Key: "ESKONF", Data: model.Data{Bits: 8},
		Value: model.Value{Precision: 1, Units: "x", Conversion: model.Conversion{Factor: 0.5}},
	}}}
	item := pubItem{origin: "a2l", reason: "origin a2l"}
	delta := "-"
	noteCanonDisplay(&item, prev, &delta)
	es := prev.Objects[0]
	if !item.displayOnly || !item.keepOrigin || item.merged != prev || delta != "display 1" {
		t.Fatalf("%+v %s", item, delta)
	}
	if es.View.Radix != 2 || es.Value.Precision != 0 || es.Value.Conversion.Factor != 0.5 || es.Value.Units != "x" {
		t.Fatalf("%+v", es.Value)
	}
	again := pubItem{origin: "a2l", reason: "origin a2l"}
	delta = "-"
	noteCanonDisplay(&again, prev, &delta)
	if again.merged != nil || delta != "-" {
		t.Fatalf("second pass %+v %s", again, delta)
	}
	det := pubItem{origin: "detected", merged: prev}
	noteCanonDisplay(&det, prev, &delta)
	if det.displayOnly {
		t.Fatal("detected")
	}
}

func TestStageLabel(t *testing.T) {
	cases := []struct{ tier, want string }{
		{"D", "1"},
		{"C", "2"},
		{"B", "3-"},
		{"A", "3"},
		{"S", "3+"},
		{"S+", "S+"},
		{"-", "-"},
		{"", "-"},
		{"D*", ""},
	}
	for _, c := range cases {
		if got := parity.StageLabel(c.tier); got != c.want {
			t.Errorf("stageLabel(%q) = %q, want %q", c.tier, got, c.want)
		}
	}
}

func TestZipDef(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "IMG-0001-20260101.zip")
	z, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(z)
	f, err := w.Create("IMG-0001.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("def")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := zipDef(path, "IMG-0001")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "def" {
		t.Fatalf("got %q", got)
	}
}

func TestInsertImageKeepsComments(t *testing.T) {
	in := "# header\n- AAA\n# note for CCC\n- CCC\n"
	got, err := insertSorted(in, "BBB", "- BBB")
	if err != nil {
		t.Fatal(err)
	}
	want := "# header\n- AAA\n- BBB\n# note for CCC\n- CCC\n"
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	first, err := insertSorted("# header\n- MMM\n", "AAA", "- AAA")
	if err != nil {
		t.Fatal(err)
	}
	if first != "# header\n- AAA\n- MMM\n" {
		t.Fatalf("first\n%s", first)
	}
}

func TestInsertLayout(t *testing.T) {
	in := "# blocks\n25A:\n  - \"1037366370\" # 4Z7907551R\n24KS:\n  - \"1037366497\" # 4B0906018DH\n  - \"1037369307\" # 8E0909518AK\n"
	got, err := insertLayout(in, "24KS", "1037369044", "4B0906018DQ")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "  - \"1037369044\" # 4B0906018DQ\n  - \"1037369307\" # 8E0909518AK\n") {
		t.Fatalf("got\n%s", got)
	}
	if !strings.Contains(got, "# blocks\n25A:\n") {
		t.Fatalf("header dropped\n%s", got)
	}
	if _, err := insertLayout(got, "24KS", "1037369044", "4B0906018DQ"); err == nil {
		t.Fatal("duplicate id accepted")
	}
	bare, err := insertLayout(in, "24KS", "1037369044", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bare, "  - \"1037369044\"\n  - \"1037369307\" # 8E0909518AK\n") {
		t.Fatalf("bare\n%s", bare)
	}
}

func TestNearestName(t *testing.T) {
	scored := []string{"4B0906018CM-0008", "4B0906018Q-0008", "06A906032NL-0003"}
	if got := nearestName("4B0906018DH-0004", scored); got != "4B0906018CM-0008" {
		t.Fatalf("nearest %s", got)
	}
}

func TestGateReason(t *testing.T) {
	high := parity.Fraction{Hit: 73, Total: 74}
	half := parity.Fraction{Hit: 37, Total: 74}
	if got := gateReason("D", high, nil, false, ""); got != "" {
		t.Fatalf("missing def: %s", got)
	}
	if got := gateReason("S+", high, nil, true, "detected"); got != "" {
		t.Fatalf("located: %s", got)
	}
	if got := gateReason("-", high, nil, false, ""); got != "grade -" {
		t.Fatalf("open grade: %s", got)
	}
	if got := gateReason("D", half, nil, false, ""); got != "confidence 37/74" {
		t.Fatalf("half: %s", got)
	}
	if got := gateReason("D", parity.Fraction{}, nil, false, ""); got != "confidence 0/0" {
		t.Fatalf("empty: %s", got)
	}
	if got := gateReason("-", high, nil, true, "handmade"); got != "" {
		t.Fatalf("manual does not wait for D: %s", got)
	}
	if got := gateReason("D", half, nil, true, "handmade"); got != "confidence 37/74" {
		t.Fatalf("manual confidence: %s", got)
	}
	if got := gateReason("C", high, nil, true, "handmade"); got != "" {
		t.Fatalf("manual: %s", got)
	}
	if got := gateReason("A", high, nil, true, "damos"); got != "origin damos" {
		t.Fatalf("damos: %s", got)
	}
	if got := gateReason("-", parity.Fraction{}, map[string]parity.Conf{"KFZW": {Reason: "axis"}}, true, "a2l"); got != "origin a2l" {
		t.Fatalf("canonical: %s", got)
	}
	if got := gateReason("-", high, nil, true, ""); got != "origin unset" {
		t.Fatalf("unset: %s", got)
	}
	turned := map[string]parity.Conf{
		"KFZW":  {Reason: "axis"},
		"LAMFA": {Reason: "axis-zeros"},
	}
	if got := gateReason("D", high, turned, true, "detected"); got != "axis KFZW" {
		t.Fatalf("hard axis: %s", got)
	}
	if got := gateReason("D", high, map[string]parity.Conf{"LAMFA": {Reason: "axis-zeros"}}, true, "detected"); got != "" {
		t.Fatalf("soft zeros: %s", got)
	}
	if got := gateReason("D", high, map[string]parity.Conf{"KFZW": {Reason: "shape"}}, true, "detected"); got != "" {
		t.Fatalf("soft shape: %s", got)
	}
	if got := gateReason("D", high, map[string]parity.Conf{"KFZW": {Reason: "body"}}, true, "detected"); got != "body KFZW" {
		t.Fatalf("hard body: %s", got)
	}
	both := map[string]parity.Conf{
		"KFZW":  {Reason: "body"},
		"LAMFA": {Reason: "axis"},
	}
	if got := gateReason("D", high, both, true, "detected"); got != "axis LAMFA" {
		t.Fatalf("axis before body: %s", got)
	}
}

func TestReference(t *testing.T) {
	refs, err := loadRefTable()
	if err != nil {
		t.Fatal(err)
	}
	prev := modelOf(
		pubObj("KFZW", 0x100, 1, ""),
		pubObj("ESKONF", 0x180, 1, ""),
		pubObj("KFLBTS", 0x200, 1, ""),
		pubObj("KFPED", 0x300, 1, ""),
		pubObj("LAMFA", 0x400, 1, ""),
	)
	loc := modelOf(
		pubObj("KFZW", 0x100, 1, ""),
		pubObj("ESKONF", 0x190, 1, ""),
		pubObj("KFLBTS_0_A", 0x200, 1, ""),
		pubObj("KFPED_0_A", 0x300, 1, ""),
		pubObj("KFPED_1_A", 0x340, 1, ""),
		pubObj("LAMFA", 0x410, 1, ""),
		pubObj("KFMIRL", 0x500, 1, ""),
	)
	if reference(prev, loc, refs) != nil {
		t.Fatal("reference without provenance")
	}
	prev.Provenance = &model.Provenance{Format: "kp", Origin: "handmade", File: "h.kp", SHA256: strings.Repeat("a", 64), Verified: true}
	r := reference(prev, loc, refs)
	if r.Origin != "handmade" || r.File != "h.kp" || r.Agree != [2]int{3, 5} || !slices.Equal(r.Except, []string{"ESKONF"}) || !slices.Equal(r.Unreferenced, []string{"KFMIRL"}) || r.Agreed() {
		t.Fatalf("%+v", r)
	}
	path := filepath.Join(t.TempDir(), "d.json")
	merged, err := mergeKept(prev, loc)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePublished(path, merged, false, r, nil); err != nil {
		t.Fatal(err)
	}
	got, err := readModel(path)
	if err != nil {
		t.Fatal(err)
	}
	if p := got.Provenance; p.Origin != "detected" || !p.Verified || p.Reference.Agree != r.Agree || prev.Provenance.Origin != "handmade" {
		t.Fatalf("%+v", p)
	}
}

func TestWritePublishedChecksum(t *testing.T) {
	m := modelOf(pubObj("KFZW", 0x100, 1, ""))
	path := filepath.Join(t.TempDir(), "d.json")
	if err := writePublished(path, m, true, nil, []byte("42/1/ME7.5/3/")); err != nil {
		t.Fatal(err)
	}
	got, err := readModel(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Checksum == nil || got.Checksum.Slot != "ME7VAG" || got.Checksum.Index != 0 {
		t.Fatalf("%+v", got.Checksum)
	}
	if err := writePublished(path, got, true, nil, []byte("44/1/M9.99/05/")); err != nil {
		t.Fatal(err)
	}
	got, err = readModel(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Checksum != nil {
		t.Fatalf("cleared %+v", got.Checksum)
	}
}

func TestSourceClass(t *testing.T) {
	agreed := &model.Reference{Agree: [2]int{4, 5}, Except: []string{"ESKONF"}}
	partial := &model.Reference{Agree: [2]int{3, 5}}
	for _, c := range []struct {
		p    *model.Provenance
		want string
	}{
		{nil, "detected"},
		{&model.Provenance{Origin: "handmade", Verified: true}, "verified"},
		{&model.Provenance{Origin: "detected", Verified: true}, "verified"},
		{&model.Provenance{Origin: "damos"}, "DAMOS"},
		{&model.Provenance{Origin: "a2l"}, "DAMOS"},
		{&model.Provenance{Origin: "handmade"}, "handmade"},
		{&model.Provenance{Origin: "detected", Reference: agreed}, "matched"},
		{&model.Provenance{Origin: "detected", Reference: partial}, "detected"},
		{&model.Provenance{Origin: "detected"}, "detected"},
	} {
		if got := parity.SourceClass(c.p); got != c.want {
			t.Errorf("%+v: %s, want %s", c.p, got, c.want)
		}
	}
}

func TestHandCover(t *testing.T) {
	manual := modelOf(pubObj("KFZW", 0x100, 0.75, "grad KW"))
	covered := modelOf(
		pubObj("KFZW", 0x100, 1, ""),
		pubObj("LAMFA", 0x200, 1, ""),
	)
	if got, n, _ := coverAll(manual, covered); got != "" || n != 1 {
		t.Fatalf("superset: %s +%d", got, n)
	}
	manual.Objects[0].Description = "map_interp_table8"
	manual.Objects[0].Comment = "hand note"
	covered.Objects[0].Description = "optimal ignition angle"
	covered.Objects[0].Comment = "map_interp_table8"
	merged, err := mergeKept(manual, covered)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Objects) != 2 {
		t.Fatalf("%d objects", len(merged.Objects))
	}
	kw := merged.Objects[0]
	if kw.Key != "KFZW" || kw.Address != 0x100 || kw.Value.Conversion.Factor != 0.75 || kw.Value.Units != "grad KW" || kw.Description != "optimal ignition angle" || kw.Comment != "hand note" {
		t.Fatalf("kept %+v", kw)
	}
	if merged.Objects[1].Key != "LAMFA" || merged.Objects[1].Value.Conversion.Factor != 1 {
		t.Fatalf("new %+v", merged.Objects[1].Value)
	}
	moved := modelOf(pubObj("KFZW", 0x300, 1, ""), pubObj("LAMFA", 0x200, 1, ""))
	if got, _, _ := coverAll(manual, moved); got != "handmade disagrees KFZW" {
		t.Fatalf("moved: %s", got)
	}
	short := modelOf(pubObj("LAMFA", 0x200, 1, ""))
	two := modelOf(pubObj("KFZW", 0x100, 0.75, "grad KW"), pubObj("LAMFA", 0x180, 1, "%%"))
	if got, _, _ := coverAll(two, short); got != "handmade short KFZW" {
		t.Fatalf("short: %s", got)
	}
	reason, n, notes := coverAll(two, modelOf(pubObj("OTHER", 0x1, 1, "")))
	if reason != "handmade short KFZW" || n != 1 || len(notes) != 3 || notes[0].line() != "short KFZW 0x100" || notes[1].line() != "short LAMFA 0x180" || notes[2].line() != "added OTHER 0x1" {
		t.Fatalf("detail %s +%d %+v", reason, n, notes)
	}
	if _, n, notes = coverAll(manual, covered); n != 1 || len(notes) != 1 || notes[0].line() != "added LAMFA 0x200" {
		t.Fatalf("added %+v +%d", notes, n)
	}
	same := modelOf(pubObj("KFZW", 0x100, 1, ""))
	if got, n, _ := coverAll(manual, same); got != "identical" || n != 0 {
		t.Fatalf("identical: %s +%d", got, n)
	}
	shifted, err := mergeKept(manual, modelOf(pubObj("KFZW", 0x300, 1, "raw")))
	if err != nil {
		t.Fatal(err)
	}
	if shifted.Objects[0].Address != 0x100 || shifted.Objects[0].Value.Conversion.Factor != 0.75 || shifted.Objects[0].Value.Units != "grad KW" {
		t.Fatalf("moved name changed the base: %+v", shifted.Objects[0])
	}
	if n := corrections(manual, merged); n != 1 {
		t.Fatalf("corrections %d", n)
	}
	unchanged, err := mergeKept(manual, modelOf(pubObj("KFZW", 0x100, 1, "")))
	if err != nil {
		t.Fatal(err)
	}
	if n := corrections(manual, unchanged); n != 0 {
		t.Fatalf("unchanged %d", n)
	}
	shortMoved := modelOf(pubObj("LAMFA", 0x180, 1, "%%"), pubObj("KFZW", 0x100, 0.75, "grad KW"))
	shortMoved.Objects[1].Description = "old"
	shortMoved.Objects[1].Comment = "oldc"
	locatedMoved := modelOf(pubObj("KFZW", 0x300, 1, "raw"), pubObj("OTHER", 0x400, 2, "rpm"))
	locatedMoved.Objects[0].Description = "optimal"
	locatedMoved.Objects[0].Comment = "needle"
	reason, _, notes = coverAll(shortMoved, locatedMoved)
	if reason != "handmade short LAMFA" || moveCount(notes) != 1 || !hasShort(notes) || partialDelta(1, 1) != "~1 +1" {
		t.Fatalf("short correction %s %+v", reason, notes)
	}
	fixed := applyMoves(shortMoved, locatedMoved, notes)
	zw, lam := fixed.Objects[1], fixed.Objects[0]
	if zw.Address != 0x300 || zw.Value.Conversion.Factor != 0.75 || zw.Value.Units != "grad KW" || zw.Description != "optimal" || zw.Comment != "needle" {
		t.Fatalf("corrected %+v", zw)
	}
	if lam.Address != 0x180 || lam.Key != "LAMFA" {
		t.Fatalf("short kept %+v", lam)
	}
	if len(fixed.Objects) != 3 || fixed.Objects[2].Key != "OTHER" || fixed.Objects[2].Address != 0x400 || fixed.Objects[2].Value.Units != "rpm" {
		t.Fatalf("added %+v", fixed.Objects)
	}
	if shortMoved.Objects[1].Address != 0x100 {
		t.Fatal("base mutated")
	}
	autoPrev := modelOf(pubObj("KFZW", 0x100, 1, ""))
	autoPrev.Provenance = &model.Provenance{Origin: "detected"}
	autoPrev.Objects[0].Comment = "old-needle"
	autoLoc := modelOf(pubObj("KFZW", 0x100, 1, ""))
	autoLoc.Objects[0].Comment = "map_interp_table8"
	autoMerged, err := mergeKept(autoPrev, autoLoc)
	if err != nil {
		t.Fatal(err)
	}
	if autoMerged.Objects[0].Comment != "map_interp_table8" {
		t.Fatalf("auto comment replace: %q", autoMerged.Objects[0].Comment)
	}
	annotateConfidence(autoMerged, map[string]parity.Conf{
		"KFZW": {High: true, Reason: "short"},
	}, nil)
	if autoMerged.Objects[0].Comment != "map_interp_table8: no scale" {
		t.Fatalf("high keeps needle: %q", autoMerged.Objects[0].Comment)
	}
	annotateConfidence(autoMerged, map[string]parity.Conf{
		"KFZW": {High: false, Reason: "peer-diff 6/192 peerA"},
	}, nil)
	if autoMerged.Objects[0].Comment != "map_interp_table8: differs from peerA by 6/192 cells: no scale" {
		t.Fatalf("low annotate: %q", autoMerged.Objects[0].Comment)
	}
	annotateConfidence(autoMerged, map[string]parity.Conf{
		"KFZW": {High: false, Reason: "peer-diff 6/192 peerA"},
	}, nil)
	if autoMerged.Objects[0].Comment != "map_interp_table8: differs from peerA by 6/192 cells: no scale" {
		t.Fatalf("annotate twice: %q", autoMerged.Objects[0].Comment)
	}
	emptyNeedle := modelOf(pubObj("LAMFA", 0x200, 1, ""))
	annotateConfidence(emptyNeedle, map[string]parity.Conf{"LAMFA": {High: false, Reason: "zeros"}}, nil)
	annotateConfidence(emptyNeedle, map[string]parity.Conf{"LAMFA": {High: false, Reason: "zeros"}}, nil)
	if emptyNeedle.Objects[0].Comment != "zero body with no zero peer: no scale" {
		t.Fatalf("empty needle doubled: %q", emptyNeedle.Objects[0].Comment)
	}
	keptConv := modelOf(pubObj("KFZW", 0x100, 0.75, "grad KW"))
	keptConv.Objects[0].Comment = "hand"
	annotateConfidence(keptConv, map[string]parity.Conf{
		"KFZW": {High: false, Reason: "zeros"},
	}, nil)
	if keptConv.Objects[0].Comment != "hand" {
		t.Fatalf("scaled keeps comment: %q", keptConv.Objects[0].Comment)
	}
	curve := modelOf(pubObj("KFZW", 0x100, 0.75, "grad KW"))
	curve.Objects[0].Shape = "1d"
	curve.Objects[0].Cols = 4
	curve.Objects[0].X = &model.Axis{Source: "unknown"}
	curve.Objects[0].Comment = "map_interp_curve8"
	annotateConfidence(curve, nil, nil)
	if curve.Objects[0].Comment != "map_interp_curve8: missing x axis" {
		t.Fatalf("missing axis: %q", curve.Objects[0].Comment)
	}
	word := modelOf(pubObj("CWLAMFAW", 0x100, 1, ""))
	word.Objects[0].Comment = "map_const"
	annotateConfidence(word, nil, nil)
	if word.Objects[0].Comment != "map_const" {
		t.Fatalf("codeword scale note: %q", word.Objects[0].Comment)
	}
	implied := modelOf(pubObj("ZYLKOR", 0x55, 1, ""))
	annotateConfidence(implied, nil, nil)
	if implied.Objects[0].Comment != "" {
		t.Fatalf("implied unity: %q", implied.Objects[0].Comment)
	}
	damosExpect := scaleExpect{expectKey("HANDRAW", "z", 8): true}
	handRaw := modelOf(pubObj("HANDRAW", 0x66, 1, ""))
	handRaw.Objects[0].Data.Bits = 8
	annotateConfidence(handRaw, nil, damosExpect)
	if handRaw.Objects[0].Comment != "no scale" {
		t.Fatalf("DAMOS expect: %q", handRaw.Objects[0].Comment)
	}
	twoAddrs := []coverNote{{op: "disagrees", key: "KFZW", have: []model.Addr{0x300, 0x400}}}
	if moveCount(twoAddrs) != 0 || applyMoves(manual, locatedMoved, twoAddrs).Objects[0].Address != 0x100 {
		t.Fatal("several addresses")
	}
	pedal := pubObj("KFPED", 0x100, 0.75, "Nm")
	pedal.Categories = []int{3}
	pedalManual := modelOf(pedal, pubObj("LAMFA", 0x180, 1, "%%"))
	pair := modelOf(
		pubObj("KFPED_0_A", 0x100, 1, ""),
		pubObj("KFPED_1_A", 0x200, 1, ""),
		pubObj("LAMFA", 0x180, 1, ""),
	)
	if got, n, _ := coverAll(pedalManual, pair); got != "" || n != 2 {
		t.Fatalf("pair covers KFPED: %s +%d", got, n)
	}
	mergedPedal, err := mergeKept(pedalManual, pair)
	if err != nil {
		t.Fatal(err)
	}
	gotKeys := map[string]*model.Object{}
	for _, o := range mergedPedal.Objects {
		gotKeys[o.Key] = o
	}
	if gotKeys["KFPED"] != nil || gotKeys["KFPED_0_A"] == nil || gotKeys["KFPED_1_A"] == nil {
		t.Fatalf("pedal keys %+v", gotKeys)
	}
	if gotKeys["KFPED_0_A"].Address != 0x100 || gotKeys["KFPED_0_A"].Value.Conversion.Factor != 0.75 || gotKeys["KFPED_0_A"].Value.Units != "Nm" {
		t.Fatalf("kept pedal %+v", gotKeys["KFPED_0_A"])
	}
	if len(gotKeys["KFPED_0_A"].Categories) != 1 || gotKeys["KFPED_0_A"].Categories[0] != 3 || gotKeys["KFPED_1_A"].Categories[0] != 3 {
		t.Fatalf("pedal categories %+v %+v", gotKeys["KFPED_0_A"].Categories, gotKeys["KFPED_1_A"].Categories)
	}
	if gotKeys["LAMFA"].Value.Units != "%%" {
		t.Fatalf("unlocated %+v", gotKeys["LAMFA"])
	}
	one := modelOf(pubObj("KFPED_0_A", 0x100, 1, ""), pubObj("LAMFA", 0x180, 1, ""))
	if got, _, _ := coverAll(pedalManual, one); got != "handmade short KFPED" {
		t.Fatalf("one variant: %s", got)
	}
	movedPair := modelOf(pubObj("KFPED_0_A", 0x300, 1, ""), pubObj("KFPED_1_A", 0x200, 1, ""), pubObj("LAMFA", 0x180, 1, ""))
	if got, _, _ := coverAll(pedalManual, movedPair); got != "handmade disagrees KFPED" {
		t.Fatalf("pair moved: %s", got)
	}
	plain := modelOf(pubObj("KFPED", 0x100, 1, ""))
	variantManual := modelOf(pubObj("KFPED_0_A", 0x100, 0.5, "Nm"))
	if got, _, _ := coverAll(variantManual, plain); got != "handmade short KFPED_0_A" {
		t.Fatalf("plain does not cover the variant: %s", got)
	}
	kept := modelOf(pubObj("KFPED_0_A", 0x100, 0.5, "Nm"), pubObj("LAMFA", 0x180, 1, ""))
	kept.Objects[0].Categories = []int{4}
	added := modelOf(pubObj("KFPED_0_A", 0x100, 1, ""), pubObj("KFPED_1_A", 0x200, 1, ""), pubObj("LAMFA", 0x180, 1, ""))
	if got, n, _ := coverAll(kept, added); got != "" || n != 1 {
		t.Fatalf("existing variant: %s +%d", got, n)
	}
	mergedKept, err := mergeKept(kept, added)
	if err != nil {
		t.Fatal(err)
	}
	var old, neu *model.Object
	for _, o := range mergedKept.Objects {
		switch o.Key {
		case "KFPED_0_A":
			old = o
		case "KFPED_1_A":
			neu = o
		}
	}
	if old == nil || old.Value.Conversion.Factor != 0.5 || neu == nil || neu.Categories[0] != 4 {
		t.Fatalf("kept variant %+v next %+v", old, neu)
	}
	ph := pubObj("obj-2", 0x50, 1, "")
	ph.ID = ""
	named := modelOf(pubObj("KFZW", 0x100, 0.75, "grad KW"), ph)
	if got, n, _ := coverAll(named, same); got != "identical" || n != 0 {
		t.Fatalf("placeholder is a name: %s +%d", got, n)
	}
	if placeholderCount(named) != 1 || placeholderCount(modelOf(pubObj("obj-2", 0x50, 1, ""))) != 0 {
		t.Fatal("placeholder count")
	}
	cleared := clearedCopy(named)
	if cleared.Objects[1].Key != "" || named.Objects[1].Key != "obj-2" {
		t.Fatalf("cleared %q base %q", cleared.Objects[1].Key, named.Objects[1].Key)
	}
}

func TestMergeKeptRelayout(t *testing.T) {
	for _, origin := range []string{"detected", "handmade"} {
		prev := modelOf(pubObj("KFMIRL", 0x100, 1, ""), pubObj("KFZW", 0x200, 0.75, "grad KW"))
		prev.Provenance = &model.Provenance{Format: "image", Origin: origin, SHA256: strings.Repeat("ab", 32)}
		loc := modelOf(pubObj("KFMIRL", 0x100, 1, ""), pubObj("KFZW", 0x200, 1, ""))
		for _, o := range loc.Objects {
			o.Data = model.Data{Bits: 16, Endian: "little"}
		}
		merged, err := mergeKept(prev, loc)
		if err != nil {
			t.Fatal(err)
		}
		if merged.Objects[0].Data.Bits != 16 || merged.Objects[1].Data.Bits != 16 {
			t.Fatalf("%s: %+v %+v", origin, merged.Objects[0].Data, merged.Objects[1].Data)
		}
		if n := corrections(prev, merged); n != 2 {
			t.Fatalf("%s: corrections %d", origin, n)
		}
	}
}

func TestMergeKeptESKONFComment(t *testing.T) {
	prev := modelOf(pubObj("ESKONF", 0x100, 1, "-"), pubObj("KFZW", 0x200, 0.75, "grad KW"))
	prev.Provenance = &model.Provenance{Origin: "handmade"}
	prev.Objects[0].Comment = "N80"
	prev.Objects[0].Rows, prev.Objects[0].Cols, prev.Objects[0].Shape = 1, 7, "1d"
	prev.Objects[1].Comment = "1/2"
	lo, hi := 0.0, 100.0
	prev.Objects[1].X = &model.Axis{
		Source: "image",
		Value:  model.Value{Units: "Upm", Conversion: model.Conversion{Factor: 40}, Precision: 1},
		View:   model.View{Radix: 10},
	}
	loc := modelOf(pubObj("ESKONF", 0x100, 1, ""), pubObj("KFZW", 0x200, 1, ""))
	loc.Objects[0].Comment = "Byte0 TEV"
	loc.Objects[0].Rows, loc.Objects[0].Cols, loc.Objects[0].Shape = 12, 1, "2d"
	addr := model.Addr(0x300)
	loc.Objects[1].X = &model.Axis{
		Source:  "image",
		Address: &addr,
		Value:   model.Value{Units: "%", Conversion: model.Conversion{Factor: 0.75}, Min: &lo, Max: &hi},
	}
	merged, err := mergeKept(prev, loc)
	if err != nil {
		t.Fatal(err)
	}
	es, zw := merged.Objects[0], merged.Objects[1]
	if es.Comment != "Byte0 TEV" || es.Rows != 12 || es.Cols != 1 || es.Shape != "2d" || es.Value.Units != "-" {
		t.Fatalf("eskonf %+v", es)
	}
	if zw.Comment != "1/2" || zw.Value.Units != "grad KW" {
		t.Fatalf("kept %+v", zw)
	}
	if zw.X == nil || zw.X.Address == nil || *zw.X.Address != addr {
		t.Fatalf("axis addr %+v", zw.X)
	}
	if zw.X.Value.Units != "Upm" || zw.X.Value.Conversion.Factor != 40 || zw.X.View.Radix != 10 {
		t.Fatalf("axis value %+v view %+v", zw.X.Value, zw.X.View)
	}
	loc.Objects[0].Comment = ""
	kept, err := mergeKept(prev, loc)
	if err != nil {
		t.Fatal(err)
	}
	if kept.Objects[0].Comment != "N80" {
		t.Fatalf("empty locator comment %q", kept.Objects[0].Comment)
	}
}

func TestStripDefaultLimits(t *testing.T) {
	ptr := func(f float64) *float64 { return &f }
	m := modelOf(pubObj("KRALH", 0x100, 0.75, "%"))
	m.Objects[0].Data = model.Data{Bits: 8}
	m.Objects[0].Value.Min, m.Objects[0].Value.Max = ptr(0), ptr(100)
	m.Objects[0].X = &model.Axis{
		Data:  &model.Data{Bits: 8},
		Value: model.Value{Units: "Upm", Conversion: model.Conversion{Factor: 40}, Min: ptr(0), Max: ptr(10200)},
	}
	m.Objects[0].Y = &model.Axis{
		Data:  &model.Data{Bits: 16},
		Value: model.Value{Units: "U/min", Conversion: model.Conversion{Factor: 0.25}, Min: ptr(0), Max: ptr(16383.75)},
	}
	m.Objects = append(m.Objects, pubObj("OTHER", 0x200, 0.75, "%"))
	m.Objects[1].Data = model.Data{Bits: 8}
	m.Objects[1].Value.Min, m.Objects[1].Value.Max = ptr(0), ptr(191.25)
	m.Objects = append(m.Objects, pubObj("WIDE", 0x300, 1, "-"))
	m.Objects[2].Data = model.Data{Bits: 20}
	m.Objects[2].Value.Min, m.Objects[2].Value.Max = ptr(0), ptr(float64((1<<20)-1))
	m.Objects = append(m.Objects, pubObj("TMNSMN", 0x400, 0.75, "Grad C"))
	m.Objects[3].Data = model.Data{Bits: 8}
	m.Objects[3].Value.Conversion.Offset = -48
	m.Objects[3].Value.Min, m.Objects[3].Value.Max = ptr(-48), ptr(143.25)
	stripDefaultLimits(m)
	for _, tc := range []struct {
		name string
		v    model.Value
		lo   *float64
		hi   float64
	}{
		{"%", m.Objects[0].Value, ptr(0), 100},
		{"Upm", m.Objects[0].X.Value, ptr(0), 10200},
		{"U/min", m.Objects[0].Y.Value, ptr(0), 16383.75},
		{"Grad C", m.Objects[3].Value, ptr(-48), 143.25},
		{"bit-span %", m.Objects[1].Value, nil, 0},
		{"2^20", m.Objects[2].Value, nil, 0},
	} {
		if tc.lo == nil {
			if tc.v.Min != nil || tc.v.Max != nil {
				t.Fatalf("%s kept %+v", tc.name, tc.v)
			}
			continue
		}
		if tc.v.Min == nil || *tc.v.Min != *tc.lo || tc.v.Max == nil || *tc.v.Max != tc.hi {
			t.Fatalf("%s %+v want %v..%v", tc.name, tc.v, *tc.lo, tc.hi)
		}
	}
}

func TestCorrectionsDuplicate(t *testing.T) {
	first := pubObj("CDSLS", 0x181AE, 1, "")
	first.Description = "CDSLS - Euro-Byte"
	second := pubObj("CDSLS", 0x181AE, 1, "")
	second.Description = "Euro-Byte"
	prev := modelOf(first, second)
	if n := corrections(prev, clearedCopy(prev)); n != 0 {
		t.Fatalf("duplicate descriptions: %d", n)
	}
	changed := clearedCopy(prev)
	changed.Objects[0].Data.Bits = 16
	if n := corrections(prev, changed); n != 1 {
		t.Fatalf("one layout: %d", n)
	}
}

func modelOf(objs ...*model.Object) *model.Model {
	return &model.Model{Schema: model.SchemaID, Objects: objs}
}

func pubObj(key string, addr uint32, factor float64, units string) *model.Object {
	return &model.Object{
		Key: key, ID: key, Shape: "value", Address: model.Addr(addr),
		Rows: 1, Cols: 1,
		Value: model.Value{Units: units, Conversion: model.Conversion{Factor: factor}},
	}
}

func TestApplyForce(t *testing.T) {
	dir := t.TempDir()
	same := modelOf(pubObj("KFZW", 0x100, 0.75, "grad KW"))
	same.Provenance = &model.Provenance{Format: "image", Origin: "detected", SHA256: strings.Repeat("ab", 32)}
	path := filepath.Join(dir, "same.json")
	b, err := canon.MarshalStamped(same, "xdfkit 0.9.9-dirty")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	item := pubItem{reason: "identical", def: path, merged: same}
	delta := "-"
	if err := applyForce(&item, &delta); err != nil {
		t.Fatal(err)
	}
	if item.reason != "identical" || delta != "-" {
		t.Fatalf("tool version: %s %s", item.reason, delta)
	}
	changed := modelOf(pubObj("KFZW", 0x100, 0.5, "grad KW"))
	changed.Provenance = same.Provenance
	item = pubItem{reason: "identical", def: path, merged: changed}
	delta = "-"
	if err := applyForce(&item, &delta); err != nil {
		t.Fatal(err)
	}
	if item.reason != "forced" || !item.keepOrigin || delta != "force" || item.merged != changed {
		t.Fatalf("recalc: reason %s keep %v delta %s", item.reason, item.keepOrigin, delta)
	}
	item = pubItem{reason: "origin damos", def: path, merged: changed}
	delta = "-"
	if err := applyForce(&item, &delta); err != nil {
		t.Fatal(err)
	}
	if item.reason != "origin damos" || delta != "-" {
		t.Fatalf("held origin: %s %s", item.reason, delta)
	}
}

func TestVerifiedAdd(t *testing.T) {
	prev := modelOf(
		pubObj("KFZW", 0x100, 0.75, "grad"),
		pubObj("OTHER", 0x180, 1, ""),
	)
	prev.Categories = []*model.Category{{ID: 22, Name: "Misfire recognition"}}
	pue := pubObj("PUE", 0x1BE6C, 0.0390625, "hPa")
	pue.Categories = []int{0}
	loc := modelOf(
		pubObj("KFZW", 0x200, 1, ""),
		pue,
	)
	loc.Categories = []*model.Category{{ID: 0, Name: "Other"}}
	got, n := verifiedAdd(prev, loc)
	if n != 1 || got == nil || len(got.Objects) != 3 {
		t.Fatalf("n=%d len=%d", n, len(got.Objects))
	}
	if got.Objects[0].Address != 0x100 || got.Objects[0].Value.Conversion.Factor != 0.75 {
		t.Fatalf("kept %+v", got.Objects[0])
	}
	if got.Objects[2].ID != "PUE" || got.Objects[2].Address != 0x1BE6C {
		t.Fatalf("added %+v", got.Objects[2])
	}
	if len(got.Categories) != 2 || got.Categories[1].Name != "Other" || got.Objects[2].Categories[0] != got.Categories[1].ID {
		t.Fatalf("category %+v %+v", got.Categories, got.Objects[2].Categories)
	}
	if again, n := verifiedAdd(got, loc); again != nil || n != 0 {
		t.Fatal("second add")
	}
}

func TestMatchStems(t *testing.T) {
	stems := []string{
		"8D0907551H-0003", "8D0907551M-0002",
		"4D1907558-0002", "4D1907558-0004",
		"022906032CS-0006", "022906032E-V007", "022906032EG-5626",
	}
	got, err := matchStems(stems, []string{"8D0907551H"})
	if err != nil || len(got) != 1 || got[0] != "8D0907551H-0003" {
		t.Fatalf("%v %v", got, err)
	}
	got, err = matchStems(stems, []string{"8D0907551H-0003.bin"})
	if err != nil || len(got) != 1 || got[0] != "8D0907551H-0003" {
		t.Fatalf("stem %v %v", got, err)
	}
	got, err = matchStems(stems, []string{"4D1907558"})
	if err != nil || len(got) != 2 || got[0] != "4D1907558-0002" || got[1] != "4D1907558-0004" {
		t.Fatalf("part %v %v", got, err)
	}
	got, err = matchStems(stems, []string{"8D0"})
	if err != nil || len(got) != 2 || got[0] != "8D0907551H-0003" || got[1] != "8D0907551M-0002" {
		t.Fatalf("short %v %v", got, err)
	}
	got, err = matchStems(stems, []string{"022906032"})
	if err != nil || len(got) != 3 {
		t.Fatalf("letter index %v %v", got, err)
	}
	got, err = matchStems(stems, []string{"022906032E"})
	if err != nil || len(got) != 2 || got[0] != "022906032E-V007" || got[1] != "022906032EG-5626" {
		t.Fatalf("longer %v %v", got, err)
	}
	if _, err := matchStems(stems, []string{"nope"}); err == nil {
		t.Fatal("missing prefix matched")
	}
	if _, err := matchStems(stems, nil); err != nil || len(must(matchStems(stems, nil))) != 0 {
		t.Fatal("empty args")
	}
}

func must(v []string, err error) []string {
	if err != nil {
		panic(err)
	}
	return v
}

func TestSetCorpusDef(t *testing.T) {
	dir := t.TempDir()
	body := "name\tsha256\tsize\tdef\nA\th\t1\t-\nB\th\t1\tdefs/B.json\n"
	path := filepath.Join(dir, "corpus.tsv")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setCorpusDef(dir, "A", "defs/A.json"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "name\tsha256\tsize\tdef\nA\th\t1\tdefs/A.json\nB\th\t1\tdefs/B.json\n"
	if string(got) != want {
		t.Fatalf("got %q", got)
	}
}
