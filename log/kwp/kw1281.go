package kwp

import (
	"errors"
	"fmt"
	"time"
)

const (
	kw1281Addr     = 0x01
	kw1281Key1     = 0x01
	kw1281Key2     = 0x8A
	kwpKey1        = 0xEF
	kwpKey2        = 0x8F
	kwpCompAt01    = 0xFE // complement after remapped KWP at 0x01
	kw1281TitleID  = 0xF6
	kw1281TitleACK = 0x09
	kw1281TitleEOC = 0x06
	kw1281BlockACK = 0x03

	// DefaultDoubleDelay is ME7Logger's default (12 * 100 ms = 1.2 s).
	DefaultDoubleDelay = 12
)

// DoubleDelay returns d*100ms when d is in 1..100; otherwise the default 1.2 s.
func DoubleDelay(d int) time.Duration {
	if d < 1 || d > 100 {
		d = DefaultDoubleDelay
	}
	return time.Duration(d) * 100 * time.Millisecond
}

// StartDoubleSlow is ME7Logger SLOW-0x00: KW1281 at 0x01, idle wait, then KWP
// at 0x01 (keys EF 8F, complement FE), StartCommunication, and Session.
func (s *Session) StartDoubleSlow(delay time.Duration) error {
	s.Src = Tester
	s.Tgt = kw1281Addr
	if err := s.slowKeys(kw1281Addr, kw1281Key1, kw1281Key2, 0, "KW1281"); err != nil {
		return err
	}
	if err := s.kw1281Handoff(); err != nil {
		return err
	}
	s.sleep(delay)
	if err := s.slowKeys(kw1281Addr, kwpKey1, kwpKey2, kwpCompAt01, "KWP"); err != nil {
		return err
	}
	s.sleep(w5)
	if err := s.startComm(); err != nil {
		return err
	}
	s.sleep(p3)
	return s.startSession(s.sessionKind())
}

// slowKeys runs SlowInit and checks keywords; wantComp 0 skips the complement check.
func (s *Session) slowKeys(addr, k1, k2, wantComp byte, label string) error {
	kb1, kb2, comp, err := s.SlowInit(addr)
	if err != nil {
		return fmt.Errorf("kwp: double slow %s init: %w", label, err)
	}
	if kb1 != k1 || kb2 != k2 {
		return fmt.Errorf("kwp: double slow %s keys 0x%02X 0x%02X (want 0x%02X 0x%02X)", label, kb1, kb2, k1, k2)
	}
	if wantComp != 0 && comp != wantComp {
		return fmt.Errorf("kwp: double slow complement 0x%02X (want 0x%02X)", comp, wantComp)
	}
	return nil
}

func (s *Session) kw1281Handoff() error {
	got := false
	for {
		title, err := s.kw1281ReadBlock()
		if err != nil {
			if got && errors.Is(err, ErrTimeout) {
				break
			}
			return fmt.Errorf("kwp: KW1281 ident: %w", err)
		}
		got = true
		if title != kw1281TitleID {
			break
		}
	}
	if !got {
		return fmt.Errorf("kwp: KW1281 ident: no blocks")
	}
	if err := s.kw1281SendBlock(1, kw1281TitleACK); err != nil {
		return fmt.Errorf("kwp: KW1281 ACK: %w", err)
	}
	if err := s.kw1281SendBlock(2, kw1281TitleEOC); err != nil {
		return fmt.Errorf("kwp: KW1281 EOC: %w", err)
	}
	return nil
}

func (s *Session) kw1281In() (byte, error) {
	b, err := s.readByte(w1)
	if err != nil {
		return 0, err
	}
	return b, s.writeWithEcho([]byte{^b})
}

func (s *Session) kw1281Out(b byte) error {
	if err := s.writeWithEcho([]byte{b}); err != nil {
		return err
	}
	ack, err := s.readByte(w1)
	if err != nil {
		return err
	}
	if ack != ^b {
		return fmt.Errorf("KW1281 ack 0x%02X for 0x%02X", ack, b)
	}
	return nil
}

func (s *Session) kw1281ReadBlock() (title byte, err error) {
	ln, err := s.kw1281In()
	if err != nil {
		return 0, err
	}
	if ln < 3 {
		return 0, fmt.Errorf("KW1281 block length %d", ln)
	}
	buf := make([]byte, ln)
	for i := 0; i < int(ln)-1; i++ {
		if buf[i], err = s.kw1281In(); err != nil {
			return 0, err
		}
	}
	last, err := s.readByte(w1)
	if err != nil {
		return 0, err
	}
	if err := s.writeWithEcho([]byte{kw1281BlockACK}); err != nil {
		return 0, err
	}
	var sum byte = ln
	for _, c := range buf[:ln-1] {
		sum += c
	}
	if sum != last {
		return 0, fmt.Errorf("KW1281 checksum")
	}
	return buf[1], nil
}

func (s *Session) kw1281SendBlock(counter, title byte) error {
	const n = 3 // counter + title + checksum
	sum := byte(n) + counter + title
	for _, b := range []byte{n, counter, title, sum} {
		if err := s.kw1281Out(b); err != nil {
			return err
		}
	}
	ack, err := s.readByte(w1)
	if err != nil {
		return err
	}
	if ack != kw1281BlockACK {
		return fmt.Errorf("KW1281 block end 0x%02X", ack)
	}
	return nil
}
