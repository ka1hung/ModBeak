package sim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ka1hung/modbeak/internal/live"
	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/store"
)

// Events are called from the simulator's goroutines, never with a lock held.
type Events struct {
	// Changed reports a new state or client count.
	Changed func(sim string)
	// Data reports that values or counters moved.
	Data   func(sim string)
	Packet func(sim string, p modbus.Packet)
	Error  func(sim, source, watch, message string)
}

// Hub runs the simulators. Values live here whether or not one is started.
type Hub struct {
	ev Events
	// OpenSerial opens the port of an RTU simulator; tests replace it.
	OpenSerial func(modbus.SerialConfig) (io.ReadWriteCloser, error)

	mu   sync.Mutex
	sims map[string]*unit
	wg   sync.WaitGroup
}

type unit struct {
	data  *Data
	conn  live.Conn
	stop  context.CancelFunc
	conns map[io.Closer]bool // listener, clients or serial port
}

// New creates a hub.
func New(ev Events) *Hub {
	return &Hub{ev: ev, sims: map[string]*unit{}, OpenSerial: func(c modbus.SerialConfig) (io.ReadWriteCloser, error) {
		p, err := modbus.OpenSerial(c)
		if err != nil {
			return nil, err // not p: a nil serial.Port inside an interface is not nil
		}
		return p, nil
	}}
}

// Add registers a simulator with its stored values. Existing ones keep theirs.
func (h *Hub) Add(id string, cells []store.Cell) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sims[id] == nil {
		h.sims[id] = &unit{data: NewData(cells), conn: live.Conn{State: live.Offline}}
	}
}

// Remove stops and forgets a simulator.
func (h *Hub) Remove(id string) {
	h.Stop(id)
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.sims, id)
}

// Data returns the memory of a simulator, nil if it does not exist.
func (h *Hub) Data(id string) *Data {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sims[id]; s != nil {
		return s.data
	}
	return nil
}

// Conn returns the state of a simulator.
func (h *Hub) Conn(id string) live.Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sims[id]; s != nil {
		return s.conn
	}
	return live.Conn{State: live.Offline}
}

// View formats the current values of a watch.
func (h *Hub) View(w store.Watch) live.View {
	d := h.Data(w.DeviceID)
	if d == nil {
		return live.View{}
	}
	raw, auto := d.Values(w)
	return live.View{Cells: live.Cells(w, raw), Counters: d.Counters(w.ID), Auto: auto}
}

// Start opens the listener or serial port.
func (h *Hub) Start(c store.Simulator) {
	h.Stop(c.ID)
	var l net.Listener
	var port io.ReadWriteCloser
	var err error
	if c.Transport == "rtu" {
		port, err = h.OpenSerial(c.Serial())
	} else if l, err = net.Listen("tcp", net.JoinHostPort(c.Host, strconv.Itoa(c.Port))); err != nil {
		err = explain(err, c)
	}

	h.mu.Lock()
	s := h.sims[c.ID]
	if s == nil {
		h.mu.Unlock()
		closeAll(l, port)
		return
	}
	if err != nil {
		s.conn = live.Conn{State: live.Failed, Error: err.Error()}
		h.mu.Unlock()
		h.ev.Error(c.ID, "CONN", "", err.Error())
		h.ev.Changed(c.ID)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.stop, s.conns, s.conn = cancel, map[io.Closer]bool{}, live.Conn{State: live.Online}
	if port != nil {
		s.conns[port] = true
	} else {
		s.conns[l] = true
	}
	h.wg.Add(2)
	h.mu.Unlock()
	h.ev.Changed(c.ID)

	go func() {
		defer h.wg.Done()
		if port != nil {
			h.serveRTU(ctx, c, s, port)
		} else {
			h.serveTCP(ctx, c.ID, s, l)
		}
	}()
	go func() {
		defer h.wg.Done()
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if s.data.Step() {
					h.ev.Data(c.ID)
				}
			}
		}
	}()
}

func closeAll(l net.Listener, p io.Closer) {
	if l != nil {
		_ = l.Close()
	}
	if p != nil {
		_ = p.Close()
	}
}

// explain says why the address cannot be used in words.
func explain(err error, c store.Simulator) error {
	at := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	switch {
	case inUse(err):
		return fmt.Errorf("port %d is already used by another program", c.Port)
	case denied(err):
		return fmt.Errorf("not allowed to listen on %s; ports below 1024 may need administrator rights", at)
	case strings.Contains(err.Error(), "address is not valid"), strings.Contains(err.Error(), "cannot assign"):
		return fmt.Errorf("%s is not an address of this computer", c.Host)
	}
	return err
}

// Stop closes the simulator and its clients.
func (h *Hub) Stop(id string) {
	h.mu.Lock()
	s := h.sims[id]
	if s == nil {
		h.mu.Unlock()
		return
	}
	h.stopLocked(s)
	s.conn = live.Conn{State: live.Offline}
	h.mu.Unlock()
	h.ev.Changed(id)
}

func (h *Hub) stopLocked(s *unit) {
	if s.stop != nil {
		s.stop()
		s.stop = nil
	}
	for c := range s.conns {
		_ = c.Close()
	}
	s.conns = nil
}

// Close stops everything and waits.
func (h *Hub) Close() {
	h.mu.Lock()
	for _, s := range h.sims {
		h.stopLocked(s)
	}
	h.mu.Unlock()
	h.wg.Wait()
}

// fail ends a running simulator because its listener or port broke.
func (h *Hub) fail(ctx context.Context, id string, s *unit, err error) {
	h.mu.Lock()
	if ctx.Err() != nil {
		h.mu.Unlock()
		return
	}
	h.stopLocked(s)
	s.conn = live.Conn{State: live.Failed, Error: err.Error()}
	h.mu.Unlock()
	h.ev.Error(id, "CONN", "", err.Error())
	h.ev.Changed(id)
}

func (h *Hub) serveTCP(ctx context.Context, id string, s *unit, l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			h.fail(ctx, id, s, err)
			return
		}
		h.mu.Lock()
		if ctx.Err() != nil {
			h.mu.Unlock()
			_ = c.Close()
			return
		}
		s.conns[c] = true
		s.conn.Clients++
		h.wg.Add(1)
		h.mu.Unlock()
		h.ev.Changed(id)
		go func() {
			defer h.wg.Done()
			h.serveConn(id, s.data, c)
			_ = c.Close()
			h.mu.Lock()
			if ctx.Err() == nil {
				delete(s.conns, c)
				s.conn.Clients--
			}
			h.mu.Unlock()
			h.ev.Changed(id)
		}()
	}
}

func (h *Hub) serveConn(id string, d *Data, c net.Conn) {
	head := make([]byte, 7)
	for {
		if _, err := io.ReadFull(c, head); err != nil {
			return
		}
		n := int(head[4])<<8 | int(head[5])
		if head[2] != 0 || head[3] != 0 || n < 2 || n > modbus.MaxMBAPLength {
			h.ev.Error(id, "CONN", "", fmt.Sprintf("%s sent data that is not Modbus TCP; connection closed", c.RemoteAddr()))
			return
		}
		frame := append(append([]byte(nil), head...), make([]byte, n-1)...)
		if _, err := io.ReadFull(c, frame[7:]); err != nil {
			return
		}
		tid, unit := uint16(head[0])<<8|uint16(head[1]), head[6]
		res := h.answer(id, d, false, frame, unit, frame[7:], c.RemoteAddr().String(), func(pdu []byte) []byte {
			return modbus.MBAP(tid, unit, pdu)
		})
		if res == nil {
			continue
		}
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := c.Write(res); err != nil {
			return
		}
	}
}

// answer logs a request, runs it and returns the response frame or nil.
func (h *Hub) answer(id string, d *Data, rtu bool, frame []byte, unit byte, pdu []byte, from string, wrap func([]byte) []byte) []byte {
	pair := modbus.NextPair()
	h.ev.Packet(id, modbus.Packet{Time: time.Now(), RTU: rtu, Pair: pair, Data: frame})
	res, exc := d.Handle(unit, pdu)
	if res == nil {
		return nil
	}
	out := wrap(res)
	h.ev.Packet(id, modbus.Packet{Time: time.Now(), TX: true, RTU: rtu, Pair: pair, Data: out})
	if exc != 0 {
		what := fmt.Sprintf("FC%02d", pdu[0])
		if r, ok := modbus.ParseRequest(pdu); ok && r.Qty > 0 {
			what = fmt.Sprintf("FC%02d %d–%d", r.FC, r.Addr+1, r.Addr+r.Qty)
		}
		h.ev.Error(id, "EXC", what, fmt.Sprintf("%v (ID %d, from %s)", exc, unit, from))
	}
	h.ev.Data(id)
	return out
}

func (h *Hub) serveRTU(ctx context.Context, c store.Simulator, s *unit, port io.ReadWriteCloser) {
	// The operating system delivers serial data in bursts, so the gap that ends
	// an unrecognised frame must be longer than the 3.5 characters on the wire.
	silent := c.Serial().SilentTime()
	gap := max(silent, 30*time.Millisecond)
	in := make(chan []byte)
	var readErr error
	go func() {
		defer close(in)
		for {
			b := make([]byte, 512)
			n, err := port.Read(b)
			if n > 0 {
				select {
				case in <- b[:n]:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				readErr = err
				return
			}
			if n == 0 {
				time.Sleep(5 * time.Millisecond)
			}
		}
	}()

	var buf []byte
	idle := time.NewTimer(time.Hour)
	defer idle.Stop()
	reply := func(frame []byte) bool {
		unit := frame[0]
		res := h.answer(c.ID, s.data, true, frame, unit, frame[1:len(frame)-2], c.SerialPort, func(pdu []byte) []byte {
			return modbus.RTUFrame(unit, pdu)
		})
		if res == nil {
			return true
		}
		time.Sleep(silent)
		if _, err := port.Write(res); err != nil {
			h.fail(ctx, c.ID, s, err)
			return false
		}
		return true
	}
	for {
		select {
		case <-ctx.Done():
			return
		case b, ok := <-in:
			if !ok {
				h.fail(ctx, c.ID, s, fmt.Errorf("serial port %s closed: %w", c.SerialPort, errors.Join(readErr)))
				return
			}
			buf = append(buf, b...)
			for {
				n := requestLen(buf)
				if n == 0 || len(buf) < n || !modbus.CheckCRC(buf[:n]) {
					break
				}
				frame := append([]byte(nil), buf[:n]...)
				buf = buf[n:]
				if !reply(frame) {
					return
				}
			}
			idle.Reset(gap)
		case <-idle.C:
			// Silence ends the frame. A valid one here has a function code we do
			// not know; anything else is noise or traffic of other slaves.
			if len(buf) >= 4 && len(buf) <= 256 && modbus.CheckCRC(buf) && modbus.Area(int(buf[1])) == 0 && buf[1]&0x80 == 0 {
				if !reply(append([]byte(nil), buf...)) {
					return
				}
			}
			buf = nil
		}
	}
}

// requestLen is the length of the RTU request at the start of b, 0 if unknown.
func requestLen(b []byte) int {
	if len(b) < 2 {
		return 0
	}
	switch b[1] {
	case modbus.WriteCoils, modbus.WriteRegisters:
		if len(b) < 7 {
			return 0
		}
		return 9 + int(b[6])
	}
	if modbus.Area(int(b[1])) != 0 {
		return 8
	}
	return 0
}
