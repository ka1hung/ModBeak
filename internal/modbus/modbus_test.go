package modbus

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCRC(t *testing.T) {
	for _, f := range [][]byte{
		{1, 3, 0, 0, 0, 0x0A, 0xC5, 0xCD},
		{1, 1, 0, 0, 0, 8, 0x3D, 0xCC},
		{1, 6, 0, 1, 0, 3, 0x98, 0x0B},
		{1, 0x10, 0, 0, 0, 2, 0x41, 0xC8},
		{1, 4, 2, 0xFF, 0xFF, 0xB8, 0x80},
	} {
		if got := AppendCRC(append([]byte(nil), f[:len(f)-2]...)); !bytes.Equal(got, f) {
			t.Errorf("% X, want % X", got, f)
		}
		if !CheckCRC(f) {
			t.Errorf("% X rejected", f)
		}
		f[2] ^= 1
		if CheckCRC(f) {
			t.Errorf("% X accepted", f)
		}
	}
	if CheckCRC(nil) || CheckCRC([]byte{1, 2}) {
		t.Error("short frame accepted")
	}
}

func TestRTUResponseLen(t *testing.T) {
	for _, c := range [][3]int{{3, 1, 7}, {3, 10, 25}, {4, 5, 15}, {1, 1, 6}, {1, 8, 6}, {1, 9, 7}, {2, 16, 7}, {2, 17, 8},
		{5, 0, 8}, {6, 0, 8}, {15, 0, 8}, {16, 0, 8}} {
		if got := RTUResponseLen(c[0], c[1]); got != c[2] {
			t.Errorf("FC%d qty %d = %d, want %d", c[0], c[1], got, c[2])
		}
	}
}

// slave answers each request frame with what reply returns; nil is silence.
func slave(t *testing.T, reply func(n int, req []byte) []byte) (addr string, drop func()) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	drop = func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	}
	t.Cleanup(func() { _ = l.Close(); drop() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
			go func() {
				for n := 0; ; n++ {
					h := make([]byte, 6)
					if _, err := io.ReadFull(c, h); err != nil {
						return
					}
					b := make([]byte, u16(h[4:]))
					if _, err := io.ReadFull(c, b); err != nil {
						return
					}
					if r := reply(n, append(h, b...)); r != nil {
						_, _ = c.Write(r)
					}
				}
			}()
		}
	}()
	return l.Addr().String(), drop
}

func dial(t *testing.T, addr string, opt Options) *Client {
	t.Helper()
	if opt.Timeout == 0 {
		opt.Timeout = time.Second
	}
	c, err := DialTCP(context.Background(), addr, opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// answer echoes the transaction id.
func answer(req []byte, pdu ...byte) []byte { return MBAP(uint16(u16(req)), req[6], pdu) }

func TestWireFormat(t *testing.T) {
	var last []byte
	addr, _ := slave(t, func(_ int, req []byte) []byte {
		last = req
		switch req[7] {
		case 3:
			return answer(req, 3, 6, 4, 0xD2, 0, 0, 0xCA, 0xFE)
		case 1:
			return answer(req, 1, 2, 0xA5, 1)
		}
		return answer(req, req[7:12]...)
	})
	c, ctx := dial(t, addr, Options{}), context.Background()

	bits := []uint16{1, 0, 1, 0, 0, 1, 0, 1, 1}
	if v, err := c.Read(ctx, 1, 3, 0, 3); err != nil || !slices.Equal(v, []uint16{0x4D2, 0, 0xCAFE}) {
		t.Errorf("read = %04X, %v", v, err)
	}
	if want := []byte{0, 1, 0, 0, 0, 6, 1, 3, 0, 0, 0, 3}; !bytes.Equal(last, want) {
		t.Errorf("request % X", last)
	}
	if v, err := c.Read(ctx, 1, 1, 0, 9); err != nil || !slices.Equal(v, bits) {
		t.Errorf("coils = %v, %v", v, err)
	}
	for _, x := range []struct {
		run  func() error
		want []byte
	}{
		{func() error { return c.WriteRegs(ctx, 1, 5, []uint16{0x1234}) }, []byte{6, 0, 5, 0x12, 0x34}},
		{func() error { return c.WriteRegs(ctx, 1, 0, []uint16{0xDEAD, 0xBEEF}) }, []byte{16, 0, 0, 0, 2, 4, 0xDE, 0xAD, 0xBE, 0xEF}},
		{func() error { return c.WriteCoil(ctx, 1, 0, true) }, []byte{5, 0, 0, 0xFF, 0}},
		{func() error { return c.WriteCoil(ctx, 1, 0, false) }, []byte{5, 0, 0, 0, 0}},
		{func() error { return c.WriteCoils(ctx, 1, 0, bits) }, []byte{15, 0, 0, 0, 9, 2, 0xA5, 1}},
	} {
		if err := x.run(); err != nil || !bytes.Equal(last[7:], x.want) {
			t.Errorf("% X, %v, want % X", last[7:], err, x.want)
		}
	}
}

func TestErrors(t *testing.T) {
	addr, drop := slave(t, func(n int, req []byte) []byte {
		switch n {
		case 0:
			return answer(req, 0x83, 2)
		case 1:
			return nil
		case 2:
			return answer(req, 3, 2, 0, 9)
		case 3:
			return answer(req, 3, 4, 0, 9, 0, 9)
		}
		return nil
	})
	c, ctx := dial(t, addr, Options{Timeout: 150 * time.Millisecond}), context.Background()
	_, err := c.Read(ctx, 1, 3, 0, 1)
	var ex Exception
	if !errors.As(err, &ex) || ex != 2 {
		t.Errorf("exception = %v", err)
	}
	_, err = c.Read(ctx, 1, 3, 0, 1)
	var to TimeoutError
	if !errors.As(err, &to) {
		t.Errorf("timeout = %v", err)
	}
	if v, err := c.Read(ctx, 1, 3, 0, 1); err != nil || v[0] != 9 {
		t.Errorf("after a timeout = %v, %v", v, err)
	}
	if _, err = c.Read(ctx, 1, 3, 0, 1); err == nil {
		t.Error("wrong length accepted")
	}
	time.AfterFunc(30*time.Millisecond, drop)
	if _, err = c.Read(ctx, 1, 3, 0, 1); !errors.Is(err, ErrDisconnected) {
		t.Errorf("drop = %v", err)
	}
	if !c.Lost() {
		t.Error("drop not reported")
	}
	start := time.Now()
	if _, err = c.Read(ctx, 1, 3, 0, 1); !errors.Is(err, ErrDisconnected) || time.Since(start) > 50*time.Millisecond {
		t.Errorf("closed client = %v after %v", err, time.Since(start))
	}
}

func TestCloseIsNotLost(t *testing.T) {
	addr, _ := slave(t, func(int, []byte) []byte { return nil })
	c := dial(t, addr, Options{})
	c.Close()
	<-c.Done()
	if c.Lost() {
		t.Error("Close reported as lost")
	}
}

func TestDialFailure(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	_ = l.Close()
	if _, err := DialTCP(context.Background(), addr, Options{Timeout: 3 * time.Second}); err == nil || !strings.Contains(err.Error(), "nothing is listening") {
		t.Errorf("closed port: %v", err)
	}
}

func TestConcurrentRepliesOutOfOrder(t *testing.T) {
	var held []byte
	addr, _ := slave(t, func(n int, req []byte) []byte {
		r := answer(req, 3, 2, req[8], req[9]) // value = address
		if n == 0 {
			held = r
			return nil
		}
		return append(r, held...)
	})
	c := dial(t, addr, Options{})
	var wg sync.WaitGroup
	for _, a := range []int{7, 8} {
		wg.Go(func() {
			if v, err := c.Read(context.Background(), 1, 3, a, 1); err != nil || int(v[0]) != a {
				t.Errorf("addr %d = %v, %v", a, v, err)
			}
		})
	}
	wg.Wait()
}

func TestGapAndSerialize(t *testing.T) {
	var mu sync.Mutex
	var at []time.Time
	addr, _ := slave(t, func(_ int, req []byte) []byte {
		mu.Lock()
		at = append(at, time.Now())
		mu.Unlock()
		return answer(req, 3, 2, 0, 1)
	})
	c := dial(t, addr, Options{Gap: 60 * time.Millisecond})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, took, err := c.ReadTimed(context.Background(), 1, 3, 0, 1); err != nil || took > 40*time.Millisecond {
				t.Errorf("%v, %v; the gap must not count as response time", took, err)
			}
		})
	}
	wg.Wait()
	for i := 1; i < len(at); i++ {
		if d := at[i].Sub(at[i-1]); d < 45*time.Millisecond {
			t.Errorf("gap %v", d)
		}
	}
}

func TestPackets(t *testing.T) {
	addr, _ := slave(t, func(_ int, req []byte) []byte { return answer(req, 3, 2, 0x12, 0x34) })
	got := make(chan Packet, 4)
	c := dial(t, addr, Options{OnPacket: func(p Packet) { got <- p }})
	if _, err := c.Read(context.Background(), 1, 3, 0, 1); err != nil {
		t.Fatal(err)
	}
	tx, rx := <-got, <-got
	if !tx.TX || rx.TX || tx.Pair != rx.Pair || tx.Data[7] != 3 || rx.Data[7] != 3 {
		t.Errorf("tx %+v rx %+v", tx, rx)
	}
}

func TestRTU(t *testing.T) {
	a, b := net.Pipe()
	replies := [][]byte{
		AppendCRC([]byte{1, 3, 2, 0x12, 0x34}),
		AppendCRC([]byte{1, 0x83, 2}),
		{1, 3, 2, 0x12, 0x34, 0, 0},            // bad CRC
		{1, 3, 2},                              // half a frame
		AppendCRC([]byte{2, 3, 2, 0x12, 0x34}), // other slave
	}
	go func() {
		buf := make([]byte, 64)
		for _, r := range replies {
			if _, err := b.Read(buf); err != nil {
				return
			}
			for _, x := range r { // byte by byte, as a slow port would
				_, _ = b.Write([]byte{x})
			}
		}
	}()
	c := NewRTU(a, Options{Timeout: 200 * time.Millisecond})
	defer c.Close()
	for i, want := range []string{"", "Exception 02", "CRC", "incomplete response: 3 of 7", "unit 2"} {
		v, err := c.Read(context.Background(), 1, 3, 0, 1)
		if want == "" {
			if err != nil || v[0] != 0x1234 {
				t.Errorf("%d: %v, %v", i, v, err)
			}
		} else if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
			t.Errorf("%d: %v, want %q", i, err, want)
		}
	}
}
