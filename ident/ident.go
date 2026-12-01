// Package ident reads the ASCII identification record ME7 images carry:
// a 12-byte part number, a 20-byte engine id (the .ecu keeps 16), and a
// 4-digit software version, plus the 10-digit hardware and software numbers
// stored between file offsets 0x14000 and 0x1A000.
package ident

import (
	"bytes"
	"encoding/binary"
	"regexp"
	"strings"
	"unicode"
)

// ID is the [Identification] block of an .ecu file.
type ID struct {
	HWNumber   string
	SWNumber   string
	PartNumber string
	SWVersion  string
	EngineID   string
}

var (
	partRE = regexp.MustCompile(`^[0-9A-Z]{3}[0-9]{6}[0-9A-Z]{0,3} *$`)
	pairRE = regexp.MustCompile(`(0\d{9}).{0,4}(1\d{9})`)
)

// Find scans a flash image. Missing fields stay empty.
func Find(data []byte) ID {
	var id ID
	for i := 0; i+36 <= len(data); i++ {
		chunk := data[i : i+12]
		if chunk[0] == ' ' || !asciiPart(chunk) {
			continue
		}
		s := string(chunk)
		if !partRE.MatchString(s) {
			continue
		}
		eng := data[i+12 : i+32]
		if !printable(eng) {
			continue
		}
		e := string(eng)
		if !strings.Contains(e, "/") && !strings.Contains(e, "VT") {
			continue
		}
		ver := data[i+32 : i+36]
		if !digits(ver) {
			continue
		}
		id.PartNumber = s
		id.EngineID = string(eng[:16])
		id.SWVersion = string(ver)
		break
	}
	lo, hi := 0x14000, 0x1A000
	if hi > len(data) {
		lo, hi = 0, len(data)
	}
	if lo < len(data) {
		if m := pairRE.FindSubmatch(data[lo:hi]); m != nil {
			id.HWNumber = string(m[1])
			id.SWNumber = string(m[2])
		}
	}
	return id
}

func asciiPart(b []byte) bool {
	for _, c := range b {
		if c != ' ' && !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func printable(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c >= 0x7f {
			return false
		}
	}
	return true
}

func digits(b []byte) bool {
	for _, c := range b {
		if !unicode.IsDigit(rune(c)) {
			return false
		}
	}
	return true
}

// romBase is the flash address me7sum subtracts to reach a file offset.
const romBase = 0x800000

// TableSW is the calibration id from a tag-0x60 ident table, the
// longest 0041 string me7sum keeps. A table that has no 0041 string
// yields its 1037 software number. An image with neither record uses
// the NUL-separated part and software number. Empty when none of
// those are present.
func TableSW(data []byte) string {
	if sw := tableFromScan(data); sw != "" {
		return sw
	}
	return nulSW(data)
}

func tableFromScan(data []byte) string {
	for off := 0x8000; off+6*6 < len(data); off += 2 {
		if !descRun(data, off) {
			continue
		}
		sw, part := walkTable(data, off)
		if part {
			return sw
		}
	}
	return ""
}

func descRun(data []byte, off int) bool {
	for i := 0; i < 6; i++ {
		at := off + i*6
		if at+6 > len(data) || data[at] != 0x60 {
			return false
		}
		if data[at+1] < 1 || data[at+1] > 32 {
			return false
		}
	}
	return true
}

func walkTable(data []byte, table int) (sw string, part bool) {
	var sw1037 string
	for i := 0; i < 24; i++ {
		at := table + i*6
		if at+6 > len(data) {
			break
		}
		if data[at] != 0x60 || data[at+1] == 0 {
			continue
		}
		ln := int(data[at+1])
		ptr := binary.LittleEndian.Uint16(data[at+2:])
		seg := binary.LittleEndian.Uint16(data[at+4:])
		addr := uint32(seg)<<14 | uint32(ptr)
		if addr <= romBase || int(addr)+ln > romBase+len(data) {
			continue
		}
		s := data[int(addr-romBase) : int(addr-romBase)+ln]
		if !printable(s) {
			continue
		}
		if ln == 10 && bytes.HasPrefix(s, []byte("0261")) && digits(s) {
			part = true
		}
		if id := calID(s); len(id) > len(sw) {
			sw = id
		}
		if sw1037 == "" && ln == 10 && bytes.HasPrefix(s, []byte("1037")) && digits(s) {
			sw1037 = string(s)
		}
	}
	if sw == "" {
		sw = sw1037
	}
	return sw, part
}

// calID is a 0041 calibration string. A shorter copy in the same table
// is a prefix of this one, so the longest is the id.
func calID(s []byte) string {
	if len(s) < 8 || !bytes.HasPrefix(s, []byte("0041")) {
		return ""
	}
	for _, c := range s {
		if c != ' ' && !digits([]byte{c}) && (c < 'A' || c > 'Z') {
			return ""
		}
	}
	end := len(s)
	for end > 0 && s[end-1] == ' ' {
		end--
	}
	if end < 8 {
		return ""
	}
	return string(s[:end])
}

// nulSW is the ME7.4 record: a 0261 part number, a NUL, then the 1037
// software number.
func nulSW(data []byte) string {
	key := []byte("0261")
	for i := 0; i+25 <= len(data); i++ {
		if !bytes.HasPrefix(data[i:], key) {
			continue
		}
		if !digits(data[i:i+10]) || data[i+10] != 0 {
			continue
		}
		sw := data[i+11 : i+21]
		if bytes.HasPrefix(sw, []byte("1037")) && digits(sw) && data[i+21] == 0 {
			return string(sw)
		}
	}
	return ""
}
