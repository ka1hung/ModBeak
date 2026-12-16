package modbus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Options apply to both transports.
type Options struct {
	Timeout time.Duration
	// Serialize allows one request in flight at a time. RTU always does.
	Serialize bool
	// Gap is the minimum time between requests; it implies Serialize.
	Gap time.Duration
	// OnPacket receives every frame sent or received. It must not block.
	OnPacket func(Packet)
}

// Client is one connection to a slave (TCP) or bus (RTU).
type Client struct {
	opt  Options
	rw   io.ReadWriteCloser
	rtu  bool
	turn chan struct{} // held while a serialized request is running
	last time.Time     // start of the previous serialized request

	done    chan struct{}
	once    sync.Once
	lost    atomic.Bool
	writeMu sync.Mutex

	mu      sync.Mutex
	tid     uint16
	pending map[uint16]*call // TCP; RTU uses key 0
	pairs   map[uint16]uint64
	buf     []byte
}

type call struct {
	unit   byte
	fc     byte
	want   int // RTU: full length of a normal response
	pair   uint64
	result chan result
}

type result struct {
	pdu []byte
	err error
}

var pairSeq atomic.Uint64

// NextPair returns a new Packet.Pair value.
func NextPair() uint64 { return pairSeq.Add(1) }

// DialTCP opens a Modbus TCP connection.
func DialTCP(ctx context.Context, addr string, opt Options) (*Client, error) {
	d := net.Dialer{Timeout: opt.Timeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, fmt.Errorf("connect timeout after %d ms", opt.Timeout.Milliseconds())
		}
		if errors.Is(err, errRefused) {
			return nil, fmt.Errorf("connection refused: nothing is listening on %s", addr)
		}
		return nil, err
	}
	return newClient(c, false, opt), nil
}

// NewRTU runs Modbus RTU over an open serial port.
func NewRTU(port io.ReadWriteCloser, opt Options) *Client { return newClient(port, true, opt) }

func newClient(rw io.ReadWriteCloser, rtu bool, opt Options) *Client {
	if opt.Timeout <= 0 {
		opt.Timeout = 2 * time.Second
	}
	if rtu || opt.Gap > 0 {
		opt.Serialize = true
	}
	c := &Client{opt: opt, rw: rw, rtu: rtu, turn: make(chan struct{}, 1), done: make(chan struct{}),
		pending: map[uint16]*call{}, pairs: map[uint16]uint64{}}
	go c.readLoop()
	return c
}

// Done is closed when the connection ends, either by Close or because it dropped.
func (c *Client) Done() <-chan struct{} { return c.done }

// Lost reports whether the connection ended without Close being called.
func (c *Client) Lost() bool { return c.lost.Load() }

// Close ends the connection. Requests in flight fail with ErrDisconnected.
func (c *Client) Close() { c.shutdown(false) }

func (c *Client) shutdown(lost bool) {
	c.once.Do(func() {
		c.lost.Store(lost)
		close(c.done)
		_ = c.rw.Close()
	})
}

func (c *Client) emit(tx bool, pair uint64, b []byte) {
	if c.opt.OnPacket != nil {
		c.opt.OnPacket(Packet{Time: time.Now(), TX: tx, RTU: c.rtu, Pair: pair, Data: b})
	}
}

// Do sends a request PDU and returns the response PDU.
func (c *Client) Do(ctx context.Context, unit byte, pdu []byte) ([]byte, error) {
	res, _, err := c.do(ctx, unit, pdu)
	return res, err
}

// do also returns the time from sending to the answer, without the wait for
// other requests or the gap.
func (c *Client) do(ctx context.Context, unit byte, pdu []byte) (res []byte, took time.Duration, err error) {
	if c.opt.Serialize {
		select {
		case c.turn <- struct{}{}:
		case <-c.done:
			return nil, took, ErrDisconnected
		case <-ctx.Done():
			return nil, took, ctx.Err()
		}
		defer func() { <-c.turn }()
		if wait := c.opt.Gap - time.Since(c.last); wait > 0 {
			if err := c.sleep(ctx, wait); err != nil {
				return nil, took, err
			}
		}
		c.last = time.Now()
	}
	select {
	case <-c.done:
		return nil, took, ErrDisconnected
	default:
	}

	req, _ := ParseRequest(pdu)
	cl := &call{unit: unit, fc: pdu[0], want: RTUResponseLen(req.FC, req.Qty), pair: NextPair(), result: make(chan result, 1)}
	c.mu.Lock()
	var tid uint16
	var frame []byte
	if c.rtu {
		c.buf = nil // whatever is left belongs to an older request
		frame = RTUFrame(unit, pdu)
	} else {
		c.tid++
		if c.tid == 0 {
			c.tid = 1
		}
		tid = c.tid
		c.pairs[tid] = cl.pair
		frame = MBAP(tid, unit, pdu)
	}
	c.pending[tid] = cl
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.pending[tid] == cl {
			delete(c.pending, tid)
		}
		c.mu.Unlock()
	}()

	c.writeMu.Lock()
	start := time.Now()
	defer func() { took = time.Since(start) }()
	c.emit(true, cl.pair, frame)
	if nc, ok := c.rw.(net.Conn); ok {
		_ = nc.SetWriteDeadline(time.Now().Add(c.opt.Timeout))
	}
	_, err = c.rw.Write(frame)
	c.writeMu.Unlock()
	if err != nil {
		c.shutdown(true)
		return nil, took, ErrDisconnected
	}

	t := time.NewTimer(c.opt.Timeout)
	defer t.Stop()
	select {
	case r := <-cl.result:
		return r.pdu, took, r.err
	case <-c.done:
		return nil, took, ErrDisconnected
	case <-ctx.Done():
		return nil, took, ctx.Err()
	case <-t.C:
		var part []byte
		if c.rtu {
			c.mu.Lock()
			part, c.buf = c.buf, nil
			c.mu.Unlock()
		}
		if len(part) > 0 {
			// Garbage or half a frame: show it, it usually means wrong serial settings.
			c.emit(false, cl.pair, part)
			return nil, took, fmt.Errorf("incomplete response: %d of %d bytes", len(part), cl.want)
		}
		return nil, took, TimeoutError(c.opt.Timeout)
	}
}

func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-c.done:
		return ErrDisconnected
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) readLoop() {
	b := make([]byte, 1024)
	for {
		n, err := c.rw.Read(b)
		if n > 0 {
			ok := true
			if c.rtu {
				c.feedRTU(b[:n])
			} else {
				ok = c.feedTCP(b[:n])
			}
			if !ok {
				err = errors.New("not a Modbus TCP stream")
			}
		}
		if err != nil {
			c.shutdown(true)
			return
		}
		if n == 0 {
			time.Sleep(5 * time.Millisecond) // a serial driver may return empty reads
		}
	}
}

func (c *Client) feedTCP(b []byte) bool {
	c.buf = append(c.buf, b...) // only touched by readLoop on TCP
	for len(c.buf) >= 6 {
		n := u16(c.buf[4:])
		if u16(c.buf[2:]) != 0 || n < 2 || n > MaxMBAPLength {
			return false
		}
		if len(c.buf) < 6+n {
			break
		}
		frame := append([]byte(nil), c.buf[:6+n]...)
		c.buf = c.buf[6+n:]
		tid := uint16(u16(frame))
		c.mu.Lock()
		cl := c.pending[tid]
		delete(c.pending, tid)
		pair := c.pairs[tid]
		delete(c.pairs, tid)
		c.mu.Unlock()
		c.emit(false, pair, frame)
		if cl != nil {
			cl.result <- cl.check(frame[6], frame[7:])
		}
	}
	return true
}

func (c *Client) feedRTU(b []byte) {
	c.mu.Lock()
	cl := c.pending[0]
	if cl == nil {
		c.mu.Unlock()
		return
	}
	c.buf = append(c.buf, b...)
	want := cl.want
	if len(c.buf) >= 2 && c.buf[1]&0x80 != 0 {
		want = 5
	}
	if len(c.buf) < want {
		c.mu.Unlock()
		return
	}
	frame := append([]byte(nil), c.buf[:want]...)
	c.buf = nil
	delete(c.pending, 0)
	c.mu.Unlock()
	c.emit(false, cl.pair, frame)
	if !CheckCRC(frame) {
		cl.result <- result{err: errors.New("CRC check failed")}
		return
	}
	cl.result <- cl.check(frame[0], frame[1:want-2])
}

// check validates a response PDU against its request.
func (cl *call) check(unit byte, pdu []byte) result {
	if pdu[0] == cl.fc|0x80 {
		if len(pdu) < 2 {
			return result{err: errors.New("exception response is too short")}
		}
		return result{err: Exception(pdu[1])}
	}
	if pdu[0] != cl.fc {
		return result{err: fmt.Errorf("unexpected function code %02X in response", pdu[0])}
	}
	if unit != cl.unit {
		return result{err: fmt.Errorf("response from unit %d, expected %d", unit, cl.unit)}
	}
	return result{pdu: pdu}
}

// Read runs FC 01-04. Bits are returned as 0 or 1.
func (c *Client) Read(ctx context.Context, unit byte, fc, addr, qty int) ([]uint16, error) {
	v, _, err := c.ReadTimed(ctx, unit, fc, addr, qty)
	return v, err
}

// ReadTimed is Read that also returns the response time of the device.
func (c *Client) ReadTimed(ctx context.Context, unit byte, fc, addr, qty int) (v []uint16, took time.Duration, err error) {
	if fc < ReadCoils || fc > ReadInput {
		return nil, took, fmt.Errorf("unsupported function code %d", fc)
	}
	if addr < 0 || qty < 1 || addr+qty > math.MaxUint16+1 {
		return nil, took, errors.New("address out of range")
	}
	res, took, err := c.do(ctx, unit, put16(put16([]byte{byte(fc)}, addr), qty))
	if err != nil {
		return nil, took, err
	}
	n := qty * 2
	if IsBit(fc) {
		n = (qty + 7) / 8
	}
	if len(res) < 2 || int(res[1]) != n || len(res) < 2+n {
		return nil, took, errors.New("response has the wrong length")
	}
	if IsBit(fc) {
		return UnpackBits(res[2:], qty), took, nil
	}
	return UnpackRegs(res[2 : 2+n]), took, nil
}

// WriteCoil runs FC 05.
func (c *Client) WriteCoil(ctx context.Context, unit byte, addr int, on bool) error {
	v := 0
	if on {
		v = 0xFF00
	}
	_, err := c.Do(ctx, unit, put16(put16([]byte{WriteCoil}, addr), v))
	return err
}

// WriteCoils runs FC 15.
func (c *Client) WriteCoils(ctx context.Context, unit byte, addr int, v []uint16) error {
	if len(v) == 0 || len(v) > MaxWriteBits {
		return fmt.Errorf("can write 1..%d coils", MaxWriteBits)
	}
	b := PackBits(v)
	_, err := c.Do(ctx, unit, append(append(put16(put16([]byte{WriteCoils}, addr), len(v)), byte(len(b))), b...))
	return err
}

// WriteRegs uses FC 06 for one register and FC 16 for more.
func (c *Client) WriteRegs(ctx context.Context, unit byte, addr int, v []uint16) error {
	if len(v) == 0 || len(v) > MaxWriteRegs {
		return fmt.Errorf("can write 1..%d registers", MaxWriteRegs)
	}
	if addr < 0 || addr+len(v) > math.MaxUint16+1 {
		return errors.New("address out of range")
	}
	var pdu []byte
	if len(v) == 1 {
		pdu = put16(put16([]byte{WriteRegister}, addr), int(v[0]))
	} else {
		pdu = append(append(put16(put16([]byte{WriteRegisters}, addr), len(v)), byte(len(v)*2)), PackRegs(v)...)
	}
	_, err := c.Do(ctx, unit, pdu)
	return err
}
