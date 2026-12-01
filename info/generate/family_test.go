package generate

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.nyet.org/me7-logger/config"
)

func TestUnsupportedFamily(t *testing.T) {
	cases := []struct {
		part, stem, family string
	}{
		{"0261204790", "0261204790-67303621.bin", "ME7.2"},
		{"0261206241", "0261206241-56016700.bin", "ME7.8"},
		{"0261208376", "0261208376-299BFK41.bin", "ME7.4.4"},
	}
	for _, c := range cases {
		img, err := os.ReadFile(filepath.Join("..", "..", "ecu-corpus", "images", c.part, c.stem))
		if err != nil {
			t.Skip(err)
		}
		_, err = Generate(Options{Image: img, ImageName: c.stem, Scale: "off"})
		var u *Unsupported
		if !errors.As(err, &u) || u.Family != c.family || u.Error() != c.family+": map location is not implemented" {
			t.Fatalf("%s %v", c.stem, err)
		}
	}
}

func TestVAGShardSelection(t *testing.T) {
	img, err := os.ReadFile(filepath.Join("..", "..", "ecu-corpus", "images", "4B0906018", "4B0906018P-0006.bin"))
	if err != nil {
		t.Skip(err)
	}
	fam, err := config.RomFamily(img)
	if err != nil || fam != "" {
		t.Fatalf("family %q %v", fam, err)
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
