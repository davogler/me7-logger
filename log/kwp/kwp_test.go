package kwp

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"go.nyet.org/me7-logger/internal/kwptest"
)

func TestEncodeKnownFrames(t *testing.T) {
	// Captured StartCommunication request / positive reply (headerless).
	var dst [16]byte
	n, err := Encode(dst[:], 0x11, Tester, []byte{0x81})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dst[:n], []byte{0x01, 0x81, 0x82}) {
		t.Fatalf("% X", dst[:n])
	}
	tgt, src, pay, err := Decode([]byte{0x03, 0xC1, 0xEF, 0x8F, 0x42})
	if err != nil || tgt != 0 || src != 0 || !bytes.Equal(pay, []byte{0xC1, 0xEF, 0x8F}) {
		t.Fatalf("decode %02X %02X %X %v", tgt, src, pay, err)
	}
}

func TestDecodeAddressedFrame(t *testing.T) {
	frame := []byte{0x81, 0xF1, 0x11, 0xC1, 0x44}
	tgt, src, pay, err := Decode(frame)
	if err != nil || tgt != 0xF1 || src != 0x11 || !bytes.Equal(pay, []byte{0xC1}) {
		t.Fatalf("decode %02X %02X %X %v", tgt, src, pay, err)
	}
}

func TestEncodeDecodeExtendedLength(t *testing.T) {
	payload := make([]byte, 107)
	for i := range payload {
		payload[i] = byte(i)
	}
	var dst [128]byte
	n, err := Encode(dst[:], 0x11, Tester, payload)
	if err != nil {
		t.Fatal(err)
	}
	if dst[0] != 0x00 || dst[1] != byte(len(payload)) {
		t.Fatalf("header % X", dst[:4])
	}
	_, _, pay, err := Decode(dst[:n])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pay, payload) {
		t.Fatalf("round trip mismatch: got %d bytes, want %d", len(pay), len(payload))
	}
}

func TestSlowAddressBits(t *testing.T) {
	p := &bitPort{}
	if err := SendSlowAddress(p, 0x11, p.mark); err != nil {
		t.Fatal(err)
	}
	// start 0, then 0x11 LSB first (1,0,0,0,1,0,0,0), stop 1. Bit 7 is 0.
	want := []bool{false, true, false, false, false, true, false, false, false, true}
	if len(p.bits) != len(want) {
		t.Fatalf("bits %v", p.bits)
	}
	for i := range want {
		if p.bits[i] != want[i] {
			t.Fatalf("bit %d got %v want %v (%v)", i, p.bits[i], want[i], p.bits)
		}
	}
}

type bitPort struct {
	kwptest.Nop
	bits []bool
}

func (p *bitPort) mark(time.Duration) { p.bits = append(p.bits, true) }
func (p *bitPort) Break(time.Duration) error {
	p.bits = append(p.bits, false)
	return nil
}

func replyFrame(t *testing.T, pay []byte) []byte {
	t.Helper()
	var frame [16]byte
	n, err := Encode(frame[:], Tester, 0x11, pay)
	if err != nil {
		t.Fatal(err)
	}
	return append([]byte(nil), frame[:n]...)
}

func TestReadMemoryNoAlloc(t *testing.T) {
	p := &kwptest.Mem{Reply: replyFrame(t, []byte{sidReadMemPos, 0x34, 0x12}), Timeout: ErrTimeout}
	s := &Session{Port: p, Tgt: 0x11, Src: Tester, Sleep: func(time.Duration) {}}
	dst := make([]byte, 2)
	var got uint16
	allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		if err := s.ReadMemory(0x380100, 2, dst); err != nil {
			t.Fatalf("read: %v", err)
		}
		got = Word(dst, 0, 2)
	})
	if allocs != 0 {
		t.Fatalf("allocs %v", allocs)
	}
	if got != 0x1234 {
		t.Fatalf("word %x", got)
	}
}

func TestEchoMismatch(t *testing.T) {
	p := &kwptest.Mem{
		Reply:       replyFrame(t, []byte{sidReadMemPos, 0x34, 0x12}),
		Timeout:     ErrTimeout,
		CorruptEcho: true,
	}
	s := &Session{Port: p, Tgt: 0x11, Src: Tester, Sleep: func(time.Duration) {}}
	err := s.ReadMemory(0x380100, 2, make([]byte, 2))
	if err == nil || !strings.Contains(err.Error(), "echo mismatch") {
		t.Fatalf("want echo mismatch, got %v", err)
	}
}

func TestSlowInitDrainsStaleNoiseAndEcho(t *testing.T) {
	p := &kwptest.Script{Timeout: ErrTimeout, Reads: [][]byte{
		{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}, // address bit-bang leftovers
		nil,    // drain quiet
		{0x55}, // sync
		{0xEF}, // KB1
		{0x8F}, // KB2
		{0x70}, // echo of ^KB2
		{0xEE}, // complement
	}}
	s := &Session{Port: p, Sleep: func(time.Duration) {}}
	kb1, kb2, comp, err := s.SlowInit(0x11)
	if err != nil {
		t.Fatal(err)
	}
	if kb1 != 0xEF || kb2 != 0x8F || comp != 0xEE {
		t.Fatalf("got kb1=%02X kb2=%02X comp=%02X", kb1, kb2, comp)
	}
}

func TestDefineLocalFrame(t *testing.T) {
	var dst [8]byte
	n := DefineByMemoryAddress(dst[:], 0xF0, 0x380100, 2)
	if !bytes.Equal(dst[:n], []byte{sidDefineLocal, DefineByAddress, 0xF0, 0x38, 0x01, 0x00, 2}) {
		t.Fatalf("% X", dst[:n])
	}
	if ReadLocal(dst[:], 0xF0) != 2 || dst[0] != sidReadLocal {
		t.Fatal(dst[:2])
	}
}

type recPort struct {
	kwptest.Mem
	wrote []byte
}

func (p *recPort) Write(b []byte) (int, error) {
	p.wrote = append(p.wrote, b...)
	return p.Mem.Write(b)
}

func TestStartSessionKind(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind byte
		want byte
	}{
		{"default", 0, SessionDefault},
		{"explicit stock", 0x81, 0x81},
		{"development", 0x86, 0x86},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &recPort{Mem: kwptest.Mem{
				Reply:   replyFrame(t, []byte{sidStartSession + 0x40, tc.want}),
				Timeout: ErrTimeout,
			}}
			s := &Session{Port: p, Tgt: 0x11, Src: Tester, Kind: tc.kind, Sleep: func(time.Duration) {}}
			if err := s.StartSession(); err != nil {
				t.Fatal(err)
			}
			var want [16]byte
			wn, _ := Encode(want[:], 0x11, Tester, []byte{sidStartSession, tc.want})
			if !bytes.Equal(p.wrote, want[:wn]) {
				t.Fatalf("wrote % X, want % X", p.wrote, want[:wn])
			}
		})
	}
}

func TestReadMemoryNoEchoAdapter(t *testing.T) {
	reply := replyFrame(t, []byte{sidReadMemPos, 0x34, 0x12})
	dst := make([]byte, 2)

	q := &kwptest.Quiet{Mem: kwptest.Mem{Reply: reply, Timeout: ErrTimeout}}
	if err := (&Session{Port: q, Tgt: 0x11, Src: Tester, NoEcho: true, Sleep: func(time.Duration) {}}).
		ReadMemory(0x380100, 2, dst); err != nil {
		t.Fatalf("NoEcho read: %v", err)
	}
	if Word(dst, 0, 2) != 0x1234 {
		t.Fatalf("word %x", Word(dst, 0, 2))
	}

	q2 := &kwptest.Quiet{Mem: kwptest.Mem{Reply: reply, Timeout: ErrTimeout}}
	err := (&Session{Port: q2, Tgt: 0x11, Src: Tester, Sleep: func(time.Duration) {}}).
		ReadMemory(0x380100, 2, dst)
	if err == nil || !strings.Contains(err.Error(), "--no-echo") {
		t.Fatalf("want echo error mentioning --no-echo, got %v", err)
	}
}
