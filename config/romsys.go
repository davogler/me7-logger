package config

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"go.nyet.org/me7-logger/mapfile"
)

// identFamily is the family field of a Bosch identification string.
var identFamily = regexp.MustCompile(`[0-9]{1,4}/[0-9]/(M[A-Z0-9.]+)/`)

// RomSysFile is the ROMSYS family list. The first matching row wins.
const RomSysFile = "romsys.yaml"

type romRow struct {
	Family string
	Size   int
	NoEPK  bool
	Shard  string
	Words  []romWord
}

type romWord struct {
	At int
	Eq uint32
}

type romRowYAML struct {
	Family string        `yaml:"family"`
	Size   int           `yaml:"size"`
	NoEPK  bool          `yaml:"no_epk"`
	Shard  string        `yaml:"shard"`
	Words  []romWordYAML `yaml:"words"`
}

type romWordYAML struct {
	At string `yaml:"at"`
	Eq string `yaml:"eq"`
}

func loadRomSys() ([]romRow, error) {
	b, err := Read("", RomSysFile)
	if err != nil {
		return nil, err
	}
	var raw []romRowYAML
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("config: %s: %w", RomSysFile, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("config: %s: no rows", RomSysFile)
	}
	out := make([]romRow, 0, len(raw))
	for _, r := range raw {
		if r.Family == "" || r.Size <= 0 || len(r.Words) == 0 || r.Shard == "" {
			return nil, fmt.Errorf("config: %s: a row needs family, size, shard, and words", RomSysFile)
		}
		if strings.Contains(r.Shard, ".") || strings.Contains(r.Shard, "/") {
			return nil, fmt.Errorf("config: %s: %s: shard %q", RomSysFile, r.Family, r.Shard)
		}
		row := romRow{Family: r.Family, Size: r.Size, NoEPK: r.NoEPK, Shard: r.Shard}
		for _, w := range r.Words {
			at, err := mapfile.ParseUint(w.At)
			if err != nil {
				return nil, fmt.Errorf("config: %s: %s: at: %w", RomSysFile, r.Family, err)
			}
			eq, err := mapfile.ParseUint(w.Eq)
			if err != nil {
				return nil, fmt.Errorf("config: %s: %s: eq: %w", RomSysFile, r.Family, err)
			}
			if int(at)+4 > r.Size {
				return nil, fmt.Errorf("config: %s: %s: word at %s is past size", RomSysFile, r.Family, w.At)
			}
			row.Words = append(row.Words, romWord{At: int(at), Eq: uint32(eq)})
		}
		out = append(out, row)
	}
	return out, nil
}

// RomFamily returns the family from romsys.yaml when img matches a row,
// and the mapsigs.d skeleton stem generate loads for it. The first matching
// row wins. An image that matches none returns "".
func RomFamily(img []byte) (string, string, error) {
	rows, err := loadRomSys()
	if err != nil {
		return "", "", err
	}
	epk := EPK(img) != ""
	for _, r := range rows {
		if len(img) != r.Size || (r.NoEPK && epk) {
			continue
		}
		if romMatch(img, r.Words) {
			return r.Family, r.Shard, nil
		}
	}
	return "", "", nil
}

// Family is the romsys name when the image matches one, otherwise the family
// field of the Bosch ident. An image that has neither returns "".
func Family(img []byte) (string, error) {
	name, _, err := RomFamily(img)
	if err != nil || name != "" {
		return name, err
	}
	if m := identFamily.FindSubmatch(img); m != nil {
		return string(m[1]), nil
	}
	return "", nil
}

// SelectRomSigs loads one skeleton shard. Named rows for that family go there.
// The VAG common and layout shards are not loaded.
func SelectRomSigs(family, shard string) (MapSigSelection, error) {
	name := shard + ".yaml"
	parts, err := readMapSigFiles([]string{name})
	if err != nil {
		return MapSigSelection{}, fmt.Errorf("config: %s: %s: %w", RomSysFile, family, err)
	}
	return MapSigSelection{
		LayoutID: family,
		Block:    family,
		Shards:   []string{name},
		Parts:    parts,
	}, nil
}

func romMatch(img []byte, words []romWord) bool {
	for _, w := range words {
		if w.At < 0 || w.At+4 > len(img) {
			return false
		}
		if binary.LittleEndian.Uint32(img[w.At:w.At+4]) != w.Eq {
			return false
		}
	}
	return true
}
