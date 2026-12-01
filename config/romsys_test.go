package config

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestRomSysOrder(t *testing.T) {
	rows, err := loadRomSys()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ME7.2", "ME7.8", "ME7.4.4"}
	if len(rows) != len(want) {
		t.Fatalf("rows %d", len(rows))
	}
	for i, name := range want {
		if rows[i].Family != name {
			t.Fatalf("row %d %s", i, rows[i].Family)
		}
	}
	if !rows[0].NoEPK || rows[1].NoEPK || !rows[2].NoEPK {
		t.Fatalf("no_epk %+v %+v %+v", rows[0].NoEPK, rows[1].NoEPK, rows[2].NoEPK)
	}
	shards := []string{rows[0].Shard, rows[1].Shard, rows[2].Shard}
	wantShards := []string{"me72", "me78", "me744"}
	for i, s := range wantShards {
		if shards[i] != s {
			t.Fatalf("shard %d %s", i, shards[i])
		}
	}
}

func TestFamilyIdent(t *testing.T) {
	got, err := Family([]byte("42/1/ME7.1/3/6428.AA//"))
	if err != nil || got != "ME7.1" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err = Family([]byte("no ident")); err != nil || got != "" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestRomFamilySynthetic(t *testing.T) {
	me72 := romImage(524288, map[int]uint32{0x8008: 0x20, 0x800C: 0x38, 0x8014: 0x837FFF})
	if got := mustFamily(t, me72); got != "ME7.2" {
		t.Fatalf("ME7.2 %q", got)
	}
	withEPK := append([]byte(nil), me72...)
	copy(withEPK, []byte("42/1/ME7.5/x"))
	if got := mustFamily(t, withEPK); got != "" {
		t.Fatalf("ME7.2 with EPK %q", got)
	}

	me78 := romImage(1048576, map[int]uint32{0x8008: 0x20, 0x800C: 0x38, 0x8014: 0x837FFF})
	copy(me78, []byte("38/1/ME7.8/x"))
	if got := mustFamily(t, me78); got != "ME7.8" {
		t.Fatalf("ME7.8 %q", got)
	}

	me74 := romImage(524288, map[int]uint32{
		0x8008: 0x20, 0x800C: 0x38, 0x8014: 0x80FFFF, 0x803C: 0xFFFFFFFF,
	})
	if got := mustFamily(t, me74); got != "ME7.4.4" {
		t.Fatalf("ME7.4.4 %q", got)
	}

	vag := romImage(524288, map[int]uint32{0x8008: 0x20, 0x800C: 0x38, 0x8014: 0x87FFFF})
	if got := mustFamily(t, vag); got != "" {
		t.Fatalf("VAG 512KB %q", got)
	}
	vag1 := romImage(1048576, map[int]uint32{0x8008: 0x20, 0x800C: 0x38, 0x8014: 0x8FFFFF})
	if got := mustFamily(t, vag1); got != "" {
		t.Fatalf("VAG 1MB %q", got)
	}
}

func TestRomFamilyCorpus(t *testing.T) {
	cases := []struct {
		part, stem, family string
	}{
		{"0261204790", "0261204790-67303621.bin", "ME7.2"},
		{"0261206241", "0261206241-56016700.bin", "ME7.8"},
		{"0261208376", "0261208376-299BFK41.bin", "ME7.4.4"},
	}
	for _, c := range cases {
		img, err := os.ReadFile(filepath.Join("..", "ecu-corpus", "images", c.part, c.stem))
		if err != nil {
			t.Skip(err)
		}
		if got := mustFamily(t, img); got != c.family {
			t.Fatalf("%s %q", c.stem, got)
		}
	}
}

func mustFamily(t *testing.T, img []byte) string {
	t.Helper()
	got, _, err := RomFamily(img)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func romImage(n int, words map[int]uint32) []byte {
	img := make([]byte, n)
	for at, eq := range words {
		binary.LittleEndian.PutUint32(img[at:], eq)
	}
	return img
}
