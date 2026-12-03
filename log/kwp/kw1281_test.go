package kwp

import (
	"strings"
	"testing"
	"time"

	"go.nyet.org/me7-logger/internal/kwptest"
)

func TestDoubleDelayDefault(t *testing.T) {
	if DoubleDelay(0) != 1200*time.Millisecond || DoubleDelay(15) != 1500*time.Millisecond {
		t.Fatal(DoubleDelay(0), DoubleDelay(15))
	}
}

func kw1281IdentWire(counter byte) [][]byte {
	ln := byte(3)
	sum := ln + counter + kw1281TitleID
	return [][]byte{{ln}, {counter}, {kw1281TitleID}, {sum}}
}

func complementAcks(n, ctr, title byte) [][]byte {
	sum := n + ctr + title
	return [][]byte{{^n}, {^ctr}, {^title}, {^sum}, {kw1281BlockACK}}
}

// doubleSlowThroughEOC is KW1281 init + one F6 + sticky idle + ACK/EOC.
func doubleSlowThroughEOC() [][]byte {
	reads := [][]byte{nil, {0x55}, {kw1281Key1}, {kw1281Key2}, {0xFE}}
	reads = append(reads, kw1281IdentWire(0)...)
	reads = append(reads, []byte{}) // sticky idle until ACK Write
	reads = append(reads, complementAcks(3, 1, kw1281TitleACK)...)
	reads = append(reads, complementAcks(3, 2, kw1281TitleEOC)...)
	return reads
}

func TestStartDoubleSlow(t *testing.T) {
	reads := doubleSlowThroughEOC()
	reads = append(reads, nil, []byte{0x55}, []byte{kwpKey1}, []byte{kwpKey2}, []byte{kwpCompAt01})
	reads = append(reads,
		replyFrame(t, []byte{sidStartComm + 0x40, 0xEF, 0x8F}),
		replyFrame(t, []byte{sidStartSession + 0x40, 0x86}),
	)
	s := &Session{Port: &kwptest.Script{Timeout: ErrTimeout, Reads: reads}, NoEcho: true, Kind: 0x86, Sleep: func(time.Duration) {}}
	if err := s.StartDoubleSlow(0); err != nil {
		t.Fatal(err)
	}
}

func TestStartDoubleSlowWrongKW1281Keys(t *testing.T) {
	s := &Session{Port: &kwptest.Script{Timeout: ErrTimeout, Reads: [][]byte{nil, {0x55}, {0xEF}, {0x8F}, {0xEE}}}, NoEcho: true, Sleep: func(time.Duration) {}}
	err := s.StartDoubleSlow(0)
	if err == nil || !strings.Contains(err.Error(), "KW1281 keys") {
		t.Fatalf("got %v", err)
	}
}

func TestStartDoubleSlowWrongKWPKeys(t *testing.T) {
	reads := append(doubleSlowThroughEOC(), nil, []byte{0x55}, []byte{0x01}, []byte{0x8A}, []byte{0xFE})
	s := &Session{Port: &kwptest.Script{Timeout: ErrTimeout, Reads: reads}, NoEcho: true, Sleep: func(time.Duration) {}, Now: fastNow()}
	err := s.StartDoubleSlow(0)
	if err == nil || !strings.Contains(err.Error(), "KWP keys") {
		t.Fatalf("got %v", err)
	}
}

func fastNow() func() time.Time {
	base := time.Now()
	n := 0
	return func() time.Time {
		n++
		return base.Add(time.Duration(n) * time.Second)
	}
}
