package opcode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.nyet.org/me7-logger/config"
)

func testESKONF(t *testing.T) ESKONFSig {
	t.Helper()
	b, err := config.Read("", config.ESKONFFile)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := ParseESKONF(b)
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func TestESKONFSlots(t *testing.T) {
	sig := testESKONF(t)
	img := make([]byte, 0x15200)
	pat := []byte{
		0x5C, 0x32, 0x00, 0x25, 0x5C, 0x12, 0x00, 0x42, 0xF0, 0xA4,
		0xD4, 0x4A, 0xDE, 0x50, 0xD4, 0x5A, 0xE0, 0x50, 0xDA, 0x00,
	}
	copy(img[0x200:], pat)
	copy(img[0x300:], pat)
	copy(img[0x100:], []byte{0xE7, 0xF8, 0x62, 0x00, 0xDB, 0x00})
	copy(img[0x110:], []byte{0xE1, 0x08, 0xDB, 0x00})
	copy(img[0x120:], []byte{0x48, 0xC1, 0x2D, 0x08, 0x48, 0xC2, 0x2D, 0x20, 0x48, 0xC3, 0x2D, 0x20, 0xDB, 0x00})
	rec := []byte{
		0x00, 0x01, 0x80, 0x00,
		0x10, 0x01, 0x80, 0x00,
		0x10, 0x01, 0x80, 0x00,
		0x20, 0x01, 0x80, 0x00,
		0x02, 0x00,
	}
	copy(img[0x150DE:], rec)
	slots := ESKONFSlots(img, StandardDPP, sig)
	if len(slots) != 4 || slots[0].Path != 0x62 || slots[0].Name != "" || !slots[1].Null || !slots[2].Null || slots[3].Null || slots[3].Name != "TEV" {
		t.Fatalf("slots %+v", slots)
	}
	if ESKONFComment(slots, sig) != sig.Values+"\nByte0 TEV XX XX ??" {
		t.Fatal(ESKONFComment(slots, sig))
	}

	// A second copy whose near address is a different table.
	img[0x30C], img[0x30D] = 0x00, 0x40
	img[0x310], img[0x311] = 0x02, 0x40
	if ESKONFSlots(img, StandardDPP, sig) != nil {
		t.Fatal("copies disagree")
	}
}

func TestESKONFOther(t *testing.T) {
	for _, stem := range []string{"8D0907551H-0003.bin", "8D0907551G-0002.bin"} {
		text := eskonfText(t, "8D0907551", stem)
		hasESKONF(t, text, "Byte0  EV   EV  EV  EV", "Byte1  XX   ??  XX  TEV", "Byte2  XX   EKP AKF ??", "Byte5  HSH2 ??  EV  LDR", "Byte8  XX   XX  XX  XX")
	}
}

func TestESKONF551M(t *testing.T) {
	text := eskonfText(t, "8D0907551", "8D0907551M-0002.bin")
	lines := strings.Split(text, "\n")
	want := []string{
		testESKONF(t).Values,
		"Byte0  EV   EV  EV  EV",
		"Byte1  XX   ??  XX  TEV",
		"Byte2  XX   EKP AKF ??",
		"Byte3  XX   XX  XX  SLP",
		"Byte4  EV   ??  XX  ??",
		"Byte5  HSH2 ??  EV  LDR",
		"Byte8  XX   XX  XX  XX",
		"Byte11 XX   XX  XX  XX",
	}
	have := map[string]string{}
	for _, ln := range lines {
		name, _, _ := strings.Cut(ln, " ")
		have[name] = ln
	}
	for _, w := range want {
		name, _, _ := strings.Cut(w, " ")
		if have[name] != w {
			t.Fatalf("got %q want %q\n%s", have[name], w, text)
		}
	}
	if strings.Contains(text, "EAGR") || strings.Contains(text, "N80") {
		t.Fatal(text)
	}
}

func TestESKONFCH(t *testing.T) {
	text := eskonfText(t, "4B0906018", "4B0906018CH-0001.bin")
	hasESKONF(t, text,
		"Byte0 XX  XX XX  XX", "Byte1 XX  XX XX  XX",
		"Byte2 EV  EV EV  EV", "Byte3 ??  ?? LDR TEV", "Byte4 AKF ?? ??  ??",
		"Byte5 XX  XX EKP SLP", "Byte6 ??  XX ??  ??")
}

func TestESKONFB(t *testing.T) {
	text := eskonfText(t, "07K906032", "07K906032B-7615.bin")
	want := []string{
		"Byte0  EV  TEV XX  EV", "Byte1  XX  XX  EV  EV", "Byte2  EKP XX  ??  XX",
		"Byte3  XX  XX  AKF SLP", "Byte4  ??  XX  TEV XX", "Byte5  XX  XX  EV  XX",
		"Byte6  XX  XX  ??  XX", "Byte7  XX  XX  XX  TEV",
		"Byte8  XX  XX  XX  XX", "Byte11 XX  XX  XX  XX",
	}
	lines := strings.Split(text, "\n")
	have := map[string]int{}
	for _, ln := range lines {
		have[ln]++
	}
	for _, w := range want {
		if have[w] != 1 {
			t.Fatalf("missing %q\n%s", w, text)
		}
	}
	if strings.Contains(text, "LDR") || strings.Contains(text, "HSH2") {
		t.Fatal(text)
	}
}

func TestESKONFMapRows(t *testing.T) {
	b, err := config.Read("", "mapsigs.d/common.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ParseSigs(b)
	if err != nil {
		t.Fatal(err)
	}
	doc.ESKONF = testESKONF(t)
	for _, c := range []struct {
		dir, stem string
		rows      int
	}{
		{"8D0907551", "8D0907551M-0002.bin", 12},
		{"4B0906018", "4B0906018CH-0001.bin", 7},
		{"07K906032", "07K906032B-7615.bin", 12},
	} {
		img := readESKONF(t, c.dir, c.stem)
		dpp, _, _ := FindDPP(img)
		hits := MapHits(img, dpp, doc, nil)
		var hit *MapHit
		for i := range hits {
			if hits[i].Name == "ESKONF" {
				hit = &hits[i]
				break
			}
		}
		if hit == nil || hit.Rows != c.rows || hit.Cols != 1 || !hit.Plain || !hit.YOrd {
			t.Fatalf("%s %+v", c.stem, hit)
		}
	}
}

func eskonfText(t *testing.T, dir, stem string) string {
	t.Helper()
	img := readESKONF(t, dir, stem)
	dpp, _, _ := FindDPP(img)
	sig := testESKONF(t)
	return ESKONFComment(ESKONFSlots(img, dpp, sig), sig)
}

func hasESKONF(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Fatalf("missing %q\n%s", w, text)
		}
	}
}

func readESKONF(t *testing.T, dir, stem string) []byte {
	t.Helper()
	img, err := os.ReadFile(filepath.Join("..", "..", "ecu-corpus", "images", dir, stem))
	if err != nil {
		t.Skip(err)
	}
	return img
}
