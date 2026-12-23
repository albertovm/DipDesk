package main

import (
	"context"
	"encoding/binary"
	"errors"
	"math/cmplx"
	"testing"
)

// A fragmented, register-based peer, rather than the H4 text simulator.
type v2Peer struct {
	rx                          []byte
	points, index               int
	regs                        map[byte]uint64
	closed, bootloader, corrupt bool
}

func newV2Peer() *v2Peer { return &v2Peer{points: 4, index: 2, regs: map[byte]uint64{}} }
func (p *v2Peer) Read(b []byte) (int, error) {
	if p.closed {
		return 0, errors.New("disconnected")
	}
	n := min(len(b), len(p.rx), 3)
	copy(b, p.rx[:n])
	p.rx = p.rx[n:]
	return n, nil
}
func (p *v2Peer) Close() error { p.closed = true; return nil }
func (p *v2Peer) Write(b []byte) (int, error) {
	for at := 0; at < len(b); {
		switch b[at] {
		case 0:
			at++
		case 0x0d:
			p.rx = append(p.rx, '2')
			at++
		case 0x10:
			id := map[byte]byte{0xf0: 2, 0xf1: 1, 0xf2: 2, 0xf3: 1, 0xf4: 3}
			if p.bootloader {
				id[0xf3] = 0xff
			}
			p.rx = append(p.rx, id[b[at+1]])
			at += 2
		case 0x20, 0x21, 0x22, 0x23:
			size := 1 << int(b[at]-0x20)
			address := b[at+1]
			var v uint64
			for i := 0; i < size; i++ {
				v |= uint64(b[at+2+i]) << (8 * i)
			}
			p.regs[address] = v
			if address == 0x20 {
				p.points = int(v)
			}
			if address == 0x30 {
				p.index = 2 % p.points
			}
			at += 2 + size
		case 0x18:
			for j := 0; j < int(b[at+2]); j++ {
				packet := v2TestPacket(p.index)
				if p.corrupt {
					packet[31] ^= 1
				}
				p.rx = append(p.rx, packet...)
				p.index = (p.index + 1) % p.points
			}
			at += 3
		default:
			return 0, errors.New("unexpected text or opcode sent to V2")
		}
	}
	return len(b), nil
}
func v2TestPacket(index int) []byte {
	b := make([]byte, 32)
	// reference=-1000+2000j; reflection/reference=.25-.5j;
	// transmission/reference=-.5+.25j. Signed ints and nonzero reference phase.
	for i, v := range []int32{-1000, 2000, 750, 1000, 0, -1250} {
		binary.LittleEndian.PutUint32(b[4*i:], uint32(v))
	}
	binary.LittleEndian.PutUint16(b[24:], uint16(index))
	b[31] = v2Checksum(b[:31])
	return b
}
func TestV2Decode(t *testing.T) {
	b := v2TestPacket(3)
	i, a, c, err := decodeV2Point(b, 4)
	if err != nil || i != 3 || cmplx.Abs(a-(.25-.5i)) > 1e-12 || cmplx.Abs(c-(-.5+.25i)) > 1e-12 {
		t.Fatalf("decode: %d %v %v %v", i, a, c, err)
	}
	for _, kind := range []string{"checksum", "index", "reference", "length"} {
		b = v2TestPacket(3)
		switch kind {
		case "checksum":
			b[12] ^= 1
		case "index":
			binary.LittleEndian.PutUint16(b[24:], 4)
			b[31] = v2Checksum(b[:31])
		case "reference":
			clear(b[:8])
			b[31] = v2Checksum(b[:31])
		case "length":
			b = b[:20]
		}
		if _, _, _, err := decodeV2Point(b, 4); err == nil {
			t.Errorf("accepted bad %s", kind)
		}
	}
}
func TestV2ConnectScanAndClose(t *testing.T) {
	p := newV2Peer()
	d, err := openDevice(p, "V2 test")
	if err != nil {
		t.Fatal(err)
	}
	if !d.v2 || d.Version != "1.3" || d.DevCal || d.Battery() != -1 {
		t.Fatalf("wrong V2 identification: %+v", d)
	}
	// Force joined sweeps as well as two-pass averaging.
	d.MaxPoints = 4
	a, b, err := d.Scan(context.Background(), 1e6, 2e6, 8, 2, true, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range a {
		if cmplx.Abs(a[i]-(.25-.5i)) > 1e-12 || cmplx.Abs(b[i]-(-.5+.25i)) > 1e-12 {
			t.Fatalf("point %d: %v %v", i, a[i], b[i])
		}
	}
	if p.regs[0x22] != 1 {
		t.Fatal("averaging must happen on the host")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := d.Scan(ctx, 1e6, 2e6, 4, 1, true, false, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if _, _, err := d.Scan(context.Background(), 1, 2e6, 4, 1, true, false, nil); err == nil {
		t.Fatal("accepted unsupported frequency")
	}
	d.Close()
	if !p.closed || p.regs[0x26] != 2 {
		t.Fatal("did not close serial port and exit USB mode")
	}
}
func TestV2RejectBootloaderAndCorruptSweep(t *testing.T) {
	p := newV2Peer()
	p.bootloader = true
	if _, err := openDevice(p, "bootloader"); err == nil || !p.closed {
		t.Fatal("bootloader was not rejected and closed")
	}
	p = newV2Peer()
	d, err := openDevice(p, "corrupt")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p.corrupt = true
	if _, _, err := d.Scan(context.Background(), 1e6, 2e6, 4, 1, true, false, nil); err == nil {
		t.Fatal("accepted a corrupted FIFO sweep")
	}
}
