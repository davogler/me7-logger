package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"go.nyet.org/me7-logger/config"
	"go.nyet.org/me7-logger/info/parity"
	"go.nyet.org/me7-logger/internal/cli"
	"go.nyet.org/me7-logger/internal/ecucorpus"
)

const onboardHelp = `
Lists corpus images that are not in the parity set yet.
Columns are name, family, score, and add. Score is the legacy
file when that file is a full export, and how many benchmark
names sit at one address when it is short or missing. The
benchmark is the legacy floor plus the critical extras. add is
yes when --submit would write the image. A score, a missing
file, or a missing layout id does not hold it out. An unreadable
bin stays off the list.

Paths, ME7INFO_EXE, and WINE are in docs/parity.md.
` + nameArg

const (
	statusHasECU      = "has-ecu"
	statusNeeds       = "needs-ME7Info"
	statusUnsupported = "unsupported"
	statusEligible    = "eligible"
)

func cmdOnboard(args []string) error {
	fs := cli.NewFlagSet("me7parity", "onboard", "[--submit] [NAME...]", onboardHelp)
	data := fs.StringP("data", "d", "testdata/parity", "parity root `<dir>`")
	incoming := fs.String("incoming", "", "incoming `<dir>` (default <data>/incoming)")
	corpus := fs.String("corpus", ecucorpus.Dir("."), "ecu-corpus checkout `<dir>`: corpus.tsv and images/<part>/<stem>.bin; XDFKIT_CORPUS sets the default")
	submit := fs.Bool("submit", false, "add each image whose bin opens")
	if err := fs.Parse(args); err != nil {
		return err
	}
	in := *incoming
	if in == "" {
		in = filepath.Join(*data, "incoming")
	}
	c, err := ecucorpus.Load(*corpus)
	if err != nil {
		return err
	}
	o := &onboard{data: *data, in: in, c: c}
	only := fs.Args()
	if len(only) > 0 {
		if only, err = o.resolve(only); err != nil {
			return err
		}
	}
	return o.all(only, *submit)
}

func (o *onboard) all(only []string, submit bool) error {
	cands, err := o.picked(only)
	if err != nil {
		return err
	}
	var needs []string
	for _, row := range cands {
		if row.status == statusNeeds {
			needs = append(needs, row.name)
		}
	}
	if len(needs) > 0 {
		if err := o.run(needs); err != nil {
			fmt.Fprintf(os.Stderr, "me7parity: %v\n", err)
		}
		cands, err = o.picked(only)
		if err != nil {
			return err
		}
	}
	var score []string
	add := map[string]bool{}
	for _, row := range cands {
		if row.status == statusUnsupported {
			continue
		}
		score = append(score, row.name)
		add[row.name] = true
	}
	rows, err := o.triage(score)
	if err != nil {
		return err
	}
	scored := map[string]triageRow{}
	var eligible []string
	for _, row := range rows {
		scored[row.name] = row
		if row.status == statusEligible {
			eligible = append(eligible, row.name)
		}
	}
	layouts, err := o.addable(eligible)
	if err != nil {
		return err
	}
	o.printWork(cands, scored, add)
	if !submit {
		return nil
	}
	return o.writeAdded(score, layouts)
}

type onboard struct {
	data string
	in   string
	c    *ecucorpus.Corpus
}

type candidate struct {
	name, status, id, family string
}

func (o *onboard) resolve(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, nil
	}
	rows, err := o.picked(args)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.name
	}
	return out, nil
}

func (o *onboard) picked(only []string) ([]candidate, error) {
	rows, err := o.candidates()
	if err != nil {
		return nil, err
	}
	if len(only) == 0 {
		return rows, nil
	}
	names := make([]string, len(rows))
	by := map[string]candidate{}
	for i, row := range rows {
		names[i], by[row.name] = row.name, row
	}
	hit, err := matchStems(names, only)
	if err != nil {
		return nil, err
	}
	out := make([]candidate, len(hit))
	for i, n := range hit {
		out[i] = by[n]
	}
	return out, nil
}

func (o *onboard) printWork(rows []candidate, scored map[string]triageRow, add map[string]bool) {
	if len(rows) == 0 {
		return
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	nameW, famW := len("name"), len("family")
	for _, row := range rows {
		nameW = max(nameW, len(row.name))
		famW = max(famW, len(row.family))
	}
	fmt.Printf("%-*s  %-*s  score  add\n", nameW, "name", famW, "family")
	for _, row := range rows {
		fam := row.family
		if fam == "" {
			fam = "-"
		}
		score := "-"
		if got, ok := scored[row.name]; ok && got.frac != "" {
			score = got.frac
		}
		yn := "no"
		if add[row.name] {
			yn = "yes"
		}
		fmt.Printf("%-*s  %-*s  %-5s  %s\n", nameW, row.name, famW, fam, score, yn)
	}
}

func (o *onboard) candidates() ([]candidate, error) {
	scored, err := yamlNames(filepath.Join(o.data, "images.yaml"))
	if err != nil {
		return nil, err
	}
	scoredSet := map[string]struct{}{}
	for _, n := range scored {
		scoredSet[n] = struct{}{}
	}
	var rows []candidate
	for _, n := range o.c.Names() {
		if _, ok := scoredSet[n]; ok {
			continue
		}
		row, err := o.oneCandidate(n)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (o *onboard) oneCandidate(name string) (candidate, error) {
	row := candidate{name: name, status: statusNeeds}
	if o.ecuPath(name) != "" {
		row.status = statusHasECU
	}
	path, err := o.c.Path(name)
	if err != nil {
		return row, err
	}
	st, err := os.Stat(path)
	if err != nil {
		row.status = statusUnsupported
		return row, nil
	}
	img, err := os.ReadFile(path)
	if err != nil {
		return row, nil
	}
	row.family, err = config.Family(img)
	if err != nil {
		return row, err
	}
	if row.status == statusNeeds && st.Size() != 512*1024 && st.Size() != 1024*1024 {
		row.status = statusUnsupported
	}
	row.id = parity.LayoutID(img)
	return row, nil
}

func (o *onboard) layoutOf(name string) (string, error) {
	path, err := o.c.Path(name)
	if err != nil {
		return "", err
	}
	img, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return parity.LayoutID(img), nil
}

// ecuPath is the raw ME7Info output for name: NAME.ecu, or the part
// before the version suffix when that file is the one on disk.
func (o *onboard) ecuPath(name string) string {
	raw := filepath.Join(o.in, "ecus")
	for _, n := range []string{name, barePart(name)} {
		p := filepath.Join(raw, n+".ecu")
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	return ""
}

func barePart(name string) string {
	if i := strings.LastIndex(name, "-"); i > 0 {
		return name[:i]
	}
	return name
}

func (o *onboard) run(names []string) error {
	exe := os.Getenv("ME7INFO_EXE")
	if exe == "" {
		root, err := ecucorpus.ModuleRoot()
		if err != nil {
			return err
		}
		exe = filepath.Join(root, "..", "ME7L", "bin", "ME7Info.exe")
	}
	wine := os.Getenv("WINE")
	if wine == "" {
		wine = "wine"
	}
	if err := os.MkdirAll(filepath.Join(o.in, "ecus"), 0o755); err != nil {
		return err
	}
	var failed int
	for _, name := range names {
		if err := o.runOne(wine, exe, name); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d ME7Info run(s) failed", failed)
	}
	return nil
}

func (o *onboard) runOne(wine, exe, name string) error {
	out := filepath.Join(o.in, "ecus", name+".ecu")
	if st, err := os.Stat(out); err == nil && st.Size() > 0 {
		return nil
	}
	bin, err := o.c.Path(name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("ME7INFO_EXE %s: %w", exe, err)
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	absBin, err := filepath.Abs(bin)
	if err != nil {
		return err
	}
	cmd := exec.Command(wine, filepath.Base(exe), "-o", absOut, absBin)
	cmd.Dir = filepath.Dir(exe)
	log, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n%s", err, tail(string(log), 20))
	}
	st, statErr := os.Stat(out)
	if statErr != nil || st.Size() == 0 {
		return fmt.Errorf("ME7Info wrote no .ecu\n%s", tail(string(log), 20))
	}
	return nil
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

type triageRow struct {
	name, status, frac string
}

func (o *onboard) triage(names []string) ([]triageRow, error) {
	oracles := map[string]string{}
	for _, name := range names {
		src := o.ecuPath(name)
		if src == "" {
			continue
		}
		dst, err := o.copyOracle(name, src)
		if err != nil {
			return nil, err
		}
		oracles[name] = dst
	}
	if len(names) == 0 {
		return nil, nil
	}
	return o.scoreNames(names, oracles)
}

// addable is the full ME7Info images that also receive a layout id. A shared
// layout, a missing id, or a missing block stays off this list. The name is
// still written.
func (o *onboard) addable(names []string) ([]promoteSpec, error) {
	if len(names) == 0 {
		return nil, nil
	}
	scored, err := yamlNames(filepath.Join(o.data, "images.yaml"))
	if err != nil {
		return nil, err
	}
	blocks, err := layoutIDBlocks()
	if err != nil {
		return nil, err
	}
	nameBlock := map[string]string{}
	for _, n := range scored {
		id, err := o.layoutOf(n)
		if err != nil || id == "" {
			continue
		}
		nameBlock[n] = blocks[id]
	}
	sort.SliceStable(names, func(i, j int) bool {
		return layoutBlock(names[i], scored, nameBlock) != "" && layoutBlock(names[j], scored, nameBlock) == ""
	})
	claimed := map[string]string{}
	var todo []promoteSpec
	for _, name := range names {
		id, err := o.layoutOf(name)
		if err != nil {
			return nil, err
		}
		block := layoutBlock(name, scored, nameBlock)
		if id == "" || block == "" || claimed[id] != "" || o.oracleFile(name) == "" {
			continue
		}
		claimed[id] = name
		todo = append(todo, promoteSpec{name, block, id})
	}
	return todo, nil
}

// writeAdded puts every name in images.yaml. A layout id and the oracle are
// written only for specs, which already have a new id and a full file.
func (o *onboard) writeAdded(names []string, specs []promoteSpec) error {
	if len(names) == 0 {
		return nil
	}
	imgPath := filepath.Join(o.data, "images.yaml")
	root, err := ecucorpus.ModuleRoot()
	if err != nil {
		return err
	}
	layPath := filepath.Join(root, "config", config.LayoutsFile)
	imgBak, err := os.ReadFile(imgPath)
	if err != nil {
		return err
	}
	layBak, err := os.ReadFile(layPath)
	if err != nil {
		return err
	}
	prev, err := yamlNames(imgPath)
	if err != nil {
		return err
	}
	images := string(imgBak)
	for _, name := range names {
		images, err = insertSorted(images, name, "- "+name)
		if err != nil {
			return err
		}
	}
	layouts := string(layBak)
	for _, spec := range specs {
		layouts, err = insertLayout(layouts, spec.block, spec.id, barePart(spec.name))
		if err != nil {
			return err
		}
	}
	changed := false
	var copied []string
	restore := func() {
		if !changed {
			return
		}
		_ = os.WriteFile(imgPath, imgBak, 0o644)
		_ = os.WriteFile(layPath, layBak, 0o644)
		for _, p := range copied {
			_ = os.Remove(p)
		}
	}
	if err := os.WriteFile(imgPath, []byte(images), 0o644); err != nil {
		return err
	}
	changed = true
	if err := os.WriteFile(layPath, []byte(layouts), 0o644); err != nil {
		restore()
		return err
	}
	golden := filepath.Join(o.data, "ecu", "me7info")
	for _, spec := range specs {
		dst := filepath.Join(golden, spec.name+".ecu")
		if err := copyFile(dst, o.oracleFile(spec.name)); err != nil {
			restore()
			return err
		}
		copied = append(copied, dst)
	}
	rep, err := parity.Run(o.data, o.c)
	if err != nil {
		restore()
		return err
	}
	if miss := me7Misses(rep, goldens(o.data, prev), specs); len(miss) > 0 {
		restore()
		return fmt.Errorf("ME7Info parity:\n%s", strings.Join(miss, "\n"))
	}
	for _, name := range names {
		fmt.Printf("added %s\n", name)
	}
	return nil
}

func layoutBlock(name string, scored []string, nameBlock map[string]string) string {
	return nameBlock[nearestName(name, scored)]
}

func (o *onboard) copyOracle(name, src string) (string, error) {
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if !strings.Contains(string(b), "[Measurements]") {
		return "", fmt.Errorf("%s: no [Measurements] section", name)
	}
	dir := filepath.Join(o.in, "oracle")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name+".ecu")
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dst)
	if err != nil {
		return "", err
	}
	return abs, nil
}

func (o *onboard) scoreNames(names []string, oracles map[string]string) ([]triageRow, error) {
	tmp, err := os.MkdirTemp("", "me7-onboard-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"names", "datasets.yaml", "confidence.yaml"} {
		if err := os.Symlink(absJoin(o.data, name), filepath.Join(tmp, name)); err != nil {
			return nil, err
		}
	}
	var list strings.Builder
	for _, n := range names {
		fmt.Fprintf(&list, "- %s\n", n)
	}
	if err := os.WriteFile(filepath.Join(tmp, "images.yaml"), []byte(list.String()), 0o644); err != nil {
		return nil, err
	}
	if len(oracles) > 0 {
		ecu := filepath.Join(tmp, "ecu", "me7info")
		if err := os.MkdirAll(ecu, 0o755); err != nil {
			return nil, err
		}
		for n, src := range oracles {
			if err := os.Symlink(src, filepath.Join(ecu, n+".ecu")); err != nil {
				return nil, err
			}
		}
	}
	rep, err := parity.Run(tmp, o.c)
	if err != nil {
		return nil, err
	}
	got := map[string]parity.Image{}
	for _, im := range rep.ME7Info {
		got[strings.TrimSuffix(im.Name, ".bin")] = im
	}
	var out []triageRow
	for _, n := range names {
		im, ok := got[n]
		row := triageRow{name: n, frac: "0/0"}
		if ok {
			row.frac = fmt.Sprintf("%d/%d", im.Hit, im.Total)
			if oracles[n] != "" && im.Total >= parity.MinFullExport && im.Hit == im.Total {
				row.status = statusEligible
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func absJoin(elem ...string) string {
	p := filepath.Join(elem...)
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

type promoteSpec struct {
	name, block, id string
}

func (o *onboard) oracleFile(name string) string {
	p := filepath.Join(o.in, "oracle", name+".ecu")
	if st, err := os.Stat(p); err == nil && st.Size() > 0 {
		return p
	}
	return ""
}

// goldens is the images.yaml names that already have a ME7Info file.
// A row with no golden is not a score, so a later add does not fail on it.
func goldens(dir string, names []string) []string {
	var out []string
	for _, n := range names {
		st, err := os.Stat(filepath.Join(dir, "ecu", "me7info", n+".ecu"))
		if err == nil && st.Size() > 0 {
			out = append(out, n)
		}
	}
	return out
}

func me7Misses(rep *parity.Report, prev []string, specs []promoteSpec) []string {
	got := map[string]parity.Fraction{}
	for _, im := range rep.ME7Info {
		got[strings.TrimSuffix(im.Name, ".bin")] = im.Fraction
	}
	var miss []string
	for _, n := range prev {
		frac, ok := got[n]
		if !ok {
			miss = append(miss, n+" missing")
			continue
		}
		if frac.Hit != frac.Total {
			miss = append(miss, fmt.Sprintf("%s %d/%d", n, frac.Hit, frac.Total))
		}
	}
	for _, spec := range specs {
		frac, ok := got[spec.name]
		if !ok {
			miss = append(miss, spec.name+" unscored")
			continue
		}
		if frac.Total == 0 || frac.Hit != frac.Total {
			miss = append(miss, fmt.Sprintf("%s %d/%d", spec.name, frac.Hit, frac.Total))
		}
	}
	return miss
}

func nearestName(name string, scored []string) string {
	best, n := "", 0
	for _, s := range scored {
		k := 0
		for k < len(name) && k < len(s) && name[k] == s[k] {
			k++
		}
		if k > n {
			n, best = k, s
		}
	}
	return best
}

func yamlNames(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(string(b), "\n") {
		if key, ok := listKey(line); ok {
			names = append(names, key)
		}
	}
	return names, nil
}

func listKey(line string) (string, bool) {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "- ") {
		return "", false
	}
	s, _, _ = strings.Cut(strings.TrimSpace(s[2:]), " #")
	s = strings.Trim(strings.TrimSpace(s), `"`)
	return s, s != ""
}

func insertSorted(text, key, line string) (string, error) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	at := len(lines)
	for i, ln := range lines {
		k, ok := listKey(ln)
		if !ok {
			continue
		}
		if k == key {
			return "", fmt.Errorf("%s already listed", key)
		}
		if k > key {
			at = i
			for at > 0 && strings.HasPrefix(strings.TrimSpace(lines[at-1]), "#") {
				at--
			}
			// A comment above the first entry is the file header.
			if at == 0 {
				at = i
			}
			break
		}
	}
	return splice(lines, at, line), nil
}

func insertLayout(text, block, id, part string) (string, error) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	start := -1
	for i, ln := range lines {
		if ln == block+":" {
			start = i
			break
		}
	}
	if start < 0 {
		return "", fmt.Errorf("no layout block %s", block)
	}
	end := start + 1
	for end < len(lines) && strings.HasPrefix(lines[end], "  - ") {
		end++
	}
	line := "  - " + strconv.Quote(id)
	if part != "" {
		line += " # " + part
	}
	at := end
	for i := start + 1; i < end; i++ {
		k, ok := listKey(lines[i])
		if !ok {
			continue
		}
		if k == id {
			return "", fmt.Errorf("%s already in %s", id, block)
		}
		if k > id {
			at = i
			break
		}
	}
	return splice(lines, at, line), nil
}

func splice(lines []string, at int, line string) string {
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:at]...)
	out = append(out, line)
	out = append(out, lines[at:]...)
	return strings.Join(out, "\n") + "\n"
}

// layoutIDBlocks maps a layout id to its block label from config/layouts.yaml.
func layoutIDBlocks() (map[string]string, error) {
	blocks, err := config.LoadLayouts()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for block, ids := range blocks {
		for _, id := range ids {
			out[id] = block
		}
	}
	return out, nil
}

func copyFile(dst, src string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}
