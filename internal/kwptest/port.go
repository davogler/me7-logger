// Package kwptest holds serial Port fakes for kwp and logger tests.
package kwptest

import (
	"time"
)

// Nop is a Port with empty methods; embed and override Read/Write as needed.
type Nop struct{}

func (Nop) SetBaud(int) error                  { return nil }
func (Nop) Break(time.Duration) error          { return nil }
func (Nop) SetDTR(bool) error                  { return nil }
func (Nop) SetRTS(bool) error                  { return nil }
func (Nop) SetReadTimeout(time.Duration) error { return nil }
func (Nop) Write([]byte) (int, error)          { return 0, nil }
func (Nop) Read([]byte) (int, error)           { return 0, nil }
func (Nop) Close() error                       { return nil }

// Mem is a half-duplex K-line: each Write is echoed byte-for-byte, then Reply.
// Timeout must be the caller's sentinel (kwp.ErrTimeout).
type Mem struct {
	Nop
	Reply   []byte
	Timeout error
	buf     [280]byte
	echoN   int
	echoOff int
	off     int
	// CorruptEcho flips one echoed byte (for mismatch tests).
	CorruptEcho bool
}

func (p *Mem) Write(b []byte) (int, error) {
	n := copy(p.buf[p.echoN:], b)
	if p.CorruptEcho && n > 0 {
		p.buf[p.echoN+n-1] ^= 0xFF
		p.CorruptEcho = false
	}
	p.echoN += n
	return len(b), nil
}

func (p *Mem) Read(b []byte) (int, error) {
	if p.echoOff < p.echoN {
		n := copy(b, p.buf[p.echoOff:p.echoN])
		p.echoOff += n
		return n, nil
	}
	if p.off >= len(p.Reply) {
		return 0, p.Timeout
	}
	n := copy(b, p.Reply[p.off:])
	p.off += n
	return n, nil
}

// Reset clears echo and reply cursor for AllocsPerRun loops.
func (p *Mem) Reset() {
	p.off = 0
	p.echoN = 0
	p.echoOff = 0
}

// Quiet is Mem without echo: Write only resets the reply cursor.
type Quiet struct{ Mem }

func (p *Quiet) Write(b []byte) (int, error) {
	p.off = 0
	p.echoN = 0
	p.echoOff = 0
	return len(b), nil
}

// Script returns one canned chunk per Read.
// A nil chunk is a one-shot timeout (idx advances). An empty non-nil chunk
// ([]byte{}) is sticky idle until Write, so readByte retries do not consume
// later replies (use after a KW1281 ident block before the tester's ACK).
// Timeout must be the caller's sentinel (kwp.ErrTimeout).
type Script struct {
	Nop
	Reads   [][]byte
	Timeout error
	idx     int
	idle    bool
}

func (p *Script) Write(b []byte) (int, error) {
	if p.idle {
		p.idle = false
		if p.idx < len(p.Reads) && p.Reads[p.idx] != nil && len(p.Reads[p.idx]) == 0 {
			p.idx++
		}
	}
	return len(b), nil
}

func (p *Script) Read(b []byte) (int, error) {
	if p.idle {
		return 0, p.Timeout
	}
	if p.idx >= len(p.Reads) {
		return 0, p.Timeout
	}
	chunk := p.Reads[p.idx]
	if chunk != nil && len(chunk) == 0 {
		p.idle = true
		return 0, p.Timeout
	}
	p.idx++
	if chunk == nil {
		return 0, p.Timeout
	}
	return copy(b, chunk), nil
}
