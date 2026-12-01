// Package ecucorpus reads images from the shared ecu-corpus (xdfkit
// docs/corpus.md): the corpus.tsv manifest and images/<part>/<name>.bin. The corpus
// is the private git submodule at ecu-corpus/; a checkout without access leaves it
// empty, and corpus tests skip unless XDFKIT_REQUIRE_CORPUS is set.
package ecucorpus

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// ErrUnavailable is the error Load wraps when dir has no corpus.tsv.
var ErrUnavailable = errors.New("corpus not available")

// Corpus is an opened corpus: its directory and the names in its manifest,
// each with its def and family columns.
type Corpus struct {
	Dir  string
	defs map[string]string
	fams map[string]string
}

// Dir is XDFKIT_CORPUS, else ecu-corpus under root.
func Dir(root string) string {
	if d := os.Getenv("XDFKIT_CORPUS"); d != "" {
		return d
	}
	return filepath.Join(root, "ecu-corpus")
}

// Load reads dir/corpus.tsv.
func Load(dir string) (*Corpus, error) {
	path := filepath.Join(dir, "corpus.tsv")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("%w at %s (make corpus; xdfkit docs/corpus.md, Access)", ErrUnavailable, dir)
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	col, defCol, famCol := -1, -1, -1
	for i, h := range strings.Split(lines[0], "\t") {
		switch h {
		case "name":
			col = i
		case "def":
			defCol = i
		case "family":
			famCol = i
		}
	}
	if col < 0 {
		return nil, fmt.Errorf("%s: no name column", path)
	}
	c := &Corpus{Dir: dir, defs: map[string]string{}, fams: map[string]string{}}
	for n, line := range lines[1:] {
		f := strings.Split(line, "\t")
		if len(f) <= col {
			return nil, fmt.Errorf("%s:%d: no name", path, n+2)
		}
		name := f[col]
		c.defs[name] = ""
		if defCol >= 0 && defCol < len(f) && f[defCol] != "-" {
			c.defs[name] = f[defCol]
		}
		if famCol >= 0 && famCol < len(f) {
			c.fams[name] = f[famCol]
		}
	}
	return c, nil
}

// Names returns the manifest names, sorted.
func (c *Corpus) Names() []string {
	out := make([]string, 0, len(c.defs))
	for n := range c.defs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// WithDefs returns the sorted names that have a definition.
func (c *Corpus) WithDefs() []string {
	var out []string
	for n, d := range c.defs {
		if d != "" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// DefRel is the corpus.tsv def cell for name, or "" when it has none.
func (c *Corpus) DefRel(name string) string {
	return c.defs[name]
}

// Family is the corpus.tsv family cell for name.
func (c *Corpus) Family(name string) string {
	return c.fams[name]
}

// Def returns the path of a manifest name's definition, defs/<name>.json, or
// "" when it has none.
func (c *Corpus) Def(name string) string {
	if d := c.defs[name]; d != "" {
		return filepath.Join(c.Dir, d)
	}
	return ""
}

// Group is the images/ subdirectory for a manifest name: the part number with a
// trailing letter index removed. 8D0907558E-D03 is 8D0907558. A digit after
// that 9-character base is part of the number, so 0261204790 stays 0261204790.
func Group(name string) string {
	part, _, _ := strings.Cut(name, "-")
	if len(part) > 9 && part[9] >= 'A' && part[9] <= 'Z' {
		return part[:9]
	}
	return part
}

// Path returns images/<part>/<name>.bin for a manifest name.
func (c *Corpus) Path(name string) (string, error) {
	if _, ok := c.defs[name]; !ok {
		return "", fmt.Errorf("%s: not in %s", name, filepath.Join(c.Dir, "corpus.tsv"))
	}
	return filepath.Join(c.Dir, "images", Group(name), name+".bin"), nil
}

// List reads a YAML list of manifest names and returns their image paths.
func (c *Corpus) List(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var names []string
	if err := yaml.Unmarshal(b, &names); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s: no image", path)
	}
	paths := make([]string, len(names))
	for i, n := range names {
		if paths[i], err = c.Path(n); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return paths, nil
}

// TB is the part of testing.TB that Open uses.
type TB interface {
	Helper()
	Skip(args ...any)
	Fatal(args ...any)
}

// Open returns the corpus at Dir(module root) for a test. Without it, the test
// skips, or fails when XDFKIT_REQUIRE_CORPUS is set (CI).
func Open(t TB) *Corpus {
	t.Helper()
	root, err := ModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(Dir(root))
	if errors.Is(err, ErrUnavailable) && os.Getenv("XDFKIT_REQUIRE_CORPUS") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// ModuleRoot is the directory of the nearest go.mod above the working directory.
func ModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", fmt.Errorf("no go.mod above the working directory")
		}
		dir = up
	}
}
