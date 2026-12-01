package generate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.nyet.org/me7-logger/config"
)

func TestRomSysLocates(t *testing.T) {
	cases := []struct {
		part, stem, family, shard string
	}{
		{"0261204790", "0261204790-67303621.bin", "ME7.2", "me72.yaml"},
		{"0261206241", "0261206241-56016700.bin", "ME7.8", "me78.yaml"},
		{"0261208376", "0261208376-299BFK41.bin", "ME7.4.4", "me744.yaml"},
	}
	for _, c := range cases {
		img, err := os.ReadFile(filepath.Join("..", "..", "ecu-corpus", "images", c.part, c.stem))
		if err != nil {
			t.Skip(err)
		}
		res, err := Generate(Options{Image: img, ImageName: c.stem, Scale: "off"})
		if err != nil {
			t.Fatalf("%s %v", c.stem, err)
		}
		if res.Layout != c.family || !slices.Equal(res.MapShards, []string{c.shard}) {
			t.Fatalf("%s layout %q shards %v", c.stem, res.Layout, res.MapShards)
		}
		if !strings.Contains(res.MapNote, "calibration maps located") {
			t.Fatalf("%s %s", c.stem, res.MapNote)
		}
		if c.family == "ME7.2" && len(res.Maps) < 200 {
			t.Fatalf("%s located %d", c.stem, len(res.Maps))
		}
		if c.family == "ME7.4.4" {
			low := 0
			for _, m := range res.Maps {
				if m.Addr < 0x810000 {
					low++
				}
			}
			if low > 0 {
				t.Fatalf("%s %d maps below 0x810000", c.stem, low)
			}
		}
	}
}

func TestVAGShardSelection(t *testing.T) {
	img, err := os.ReadFile(filepath.Join("..", "..", "ecu-corpus", "images", "4B0906018", "4B0906018P-0006.bin"))
	if err != nil {
		t.Skip(err)
	}
	fam, shard, err := config.RomFamily(img)
	if err != nil || fam != "" || shard != "" {
		t.Fatalf("family %q shard %q %v", fam, shard, err)
	}
	res, err := Generate(Options{Image: img, ImageName: "4B0906018P-0006.bin", Scale: "off"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"common.yaml", "family.yaml", "x22.yaml"}
	if res.Layout != "X22" || !slices.Equal(res.MapShards, want) {
		t.Fatalf("layout %q shards %v", res.Layout, res.MapShards)
	}
}
