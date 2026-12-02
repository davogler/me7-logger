package xdf

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.nyet.org/xdfkit/canon"
	"go.nyet.org/xdfkit/model"
	kitxdf "go.nyet.org/xdfkit/xdf"

	"go.nyet.org/me7-logger/config"
	"go.nyet.org/me7-logger/record"
)

// slotID is the plug-in id in slots.c, the string before "}, BIN_".
var slotID = regexp.MustCompile(`"([A-Z0-9]+)" \}, BIN_`)

func TestChecksumSlotOrder(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "ME7Sum", "plugin", "slots.c"))
	if err != nil {
		t.Skip(err)
	}
	var got []string
	for _, m := range slotID.FindAllSubmatch(b, -1) {
		got = append(got, string(m[1]))
	}
	if !slices.Equal(got, csumSlots) {
		t.Fatalf("slots.c %v, table %v", got, csumSlots)
	}
	for fam, i := range csumFamily {
		if i < 0 || i >= len(csumSlots) {
			t.Fatalf("%s index %d", fam, i)
		}
	}
}

func TestChecksumUnknownFamily(t *testing.T) {
	m, _ := Model(nil, []byte("44/1/M9.99/05/"), "none")
	if m.Checksum != nil {
		t.Fatalf("%+v", m.Checksum)
	}
}

func TestChecksumSlot(t *testing.T) {
	cats, err := config.LoadCategories("")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		part, stem, slot string
		index            int
	}{
		{"4D1907558", "4D1907558-0004.bin", "ME7VAG", 0},
		{"0261204790", "0261204790-67303621.bin", "ME72", 1},
		{"0261208376", "0261208376-299BFK41.bin", "ME74", 2},
		{"0261206241", "0261206241-56016700.bin", "ME78", 3},
		{"8D0907558", "8D0907558E-D03.bin", "M38M59", 4},
		{"4B0907551", "4B0907551D-0002.bin", "ME7VAG", 0},
	}
	one := []record.Map{{Name: "KFLDHBN", Addr: 0x810000, Bits: 8}}
	for _, c := range cases {
		t.Run(c.stem, func(t *testing.T) {
			img, err := os.ReadFile(filepath.Join("..", "..", "ecu-corpus", "images", c.part, c.stem))
			if err != nil {
				t.Skip(err)
			}
			bare, _ := Model(nil, img, c.stem)
			full, _ := Model(one, img, c.stem)
			tuner, _ := Model(one, img, c.stem)
			if err := tuner.Tuner(cats); err != nil {
				t.Fatal(err)
			}
			full.Categorize(cats, Other)
			config.ApplyDisplay(full)
			want := &model.Checksum{Module: csumModule, Slot: c.slot, Index: c.index}
			for _, m := range []*model.Model{bare, full, tuner} {
				if !sameChecksum(m.Checksum, want) {
					t.Fatalf("%+v", m.Checksum)
				}
			}
			js, err := canon.MarshalStamped(full, "me7info generate")
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Checksum *model.Checksum `json:"checksum"`
			}
			if err := json.Unmarshal(js, &doc); err != nil {
				t.Fatal(err)
			}
			if !sameChecksum(doc.Checksum, want) {
				t.Fatalf("json %+v", doc.Checksum)
			}
			for _, src := range []*model.Model{full, tuner} {
				if len(src.Objects) == 0 {
					continue
				}
				b, err := kitxdf.Write(src, img, c.stem)
				if err != nil {
					t.Fatal(err)
				}
				s := string(b)
				method := fmt.Sprintf("<calculationmethod>0x%X</calculationmethod>", c.index)
				if !strings.Contains(s, "<pluginmoduleid>a3c91e07-5b46-4d18-9f2a-6e8d4c0b71f5</pluginmoduleid>") || !strings.Contains(s, "<title>"+c.slot+"</title>") || !strings.Contains(s, method) {
					t.Fatalf("xdf missing %s %s", c.slot, method)
				}
			}
		})
	}
}

func sameChecksum(a, b *model.Checksum) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
