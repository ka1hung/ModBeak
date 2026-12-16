// Package scan connects to devices, polls their watches and writes values.
package scan

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/ka1hung/modbeak/internal/live"
	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/store"
)

// Events are called from the hub's goroutines, never with its lock held.
type Events struct {
	// Watches returns the current watches of a device. It is asked again on
	// every cycle, so edits take effect on the next one.
	Watches func(device string) []store.Watch
	// Changed reports a new connection state.
	Changed func(device string)
	// Result reports new data or counters for a watch.
	Result func(watch string)
	Packet func(device string, p modbus.Packet)
	Error  func(device, source, watch, message string)
}

// Hub runs one session per connected device.
type Hub struct {
	ev Events
	// ReconnectDelay is the pause between reconnect attempts.
	ReconnectDelay time.Duration

	mu       sync.Mutex
	sessions map[string]*session
	conns    map[string]live.Conn
	results  map[string]*reading
	wg       sync.WaitGroup
}

type session struct {
	cancel context.CancelFunc
	client *modbus.Client // nil while not connected
}

type reading struct {
	spec    store.Watch // what raw was read with
	raw     []uint16
	err     string
	ok, bad int
	total   time.Duration
}

// New creates a hub.
func New(ev Events) *Hub {
	return &Hub{ev: ev, ReconnectDelay: 3 * time.Second, sessions: map[string]*session{},
		conns: map[string]live.Conn{}, results: map[string]*reading{}}
}

// openSerial is replaced in tests.
var openSerial = func(c modbus.SerialConfig) (io.ReadWriteCloser, error) { return modbus.OpenSerial(c) }

// Dial opens a connection to a device.
func Dial(ctx context.Context, d store.Device, onPacket func(modbus.Packet)) (*modbus.Client, error) {
	opt := modbus.Options{
		Timeout:   time.Duration(d.TimeoutMs) * time.Millisecond,
		Serialize: d.SerializeRequests,
		Gap:       time.Duration(d.MinRequestGapMs) * time.Millisecond,
		OnPacket:  onPacket,
	}
	if d.Transport == "rtu" {
		p, err := openSerial(d.Serial())
		if err != nil {
			return nil, err
		}
		return modbus.NewRTU(p, opt), nil
	}
	return modbus.DialTCP(ctx, net.JoinHostPort(d.Host, strconv.Itoa(d.Port)), opt)
}

// Connect starts a session, replacing a running one or a pending reconnect.
func (h *Hub) Connect(d store.Device) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{cancel: cancel}
	h.mu.Lock()
	h.stopLocked(d.ID)
	h.sessions[d.ID] = s
	h.conns[d.ID] = live.Conn{State: live.Connecting}
	h.wg.Add(1)
	h.mu.Unlock()
	h.ev.Changed(d.ID)
	go func() {
		defer h.wg.Done()
		defer cancel()
		h.run(ctx, d, s)
	}()
}

// Disconnect ends the session and cancels any reconnect.
func (h *Hub) Disconnect(id string) {
	h.mu.Lock()
	h.stopLocked(id)
	delete(h.conns, id)
	h.mu.Unlock()
	h.ev.Changed(id)
}

func (h *Hub) stopLocked(id string) {
	if s := h.sessions[id]; s != nil {
		s.cancel()
		if s.client != nil {
			s.client.Close()
		}
		delete(h.sessions, id)
	}
}

// Close ends all sessions and waits for them.
func (h *Hub) Close() {
	h.mu.Lock()
	for id := range h.sessions {
		h.stopLocked(id)
	}
	h.mu.Unlock()
	h.wg.Wait()
}

// set changes the state of a session unless it has been replaced.
func (h *Hub) set(id string, s *session, c *modbus.Client, state, msg string) bool {
	h.mu.Lock()
	if h.sessions[id] != s {
		h.mu.Unlock()
		return false
	}
	s.client = c
	h.conns[id] = live.Conn{State: state, Error: msg}
	h.mu.Unlock()
	h.ev.Changed(id)
	return true
}

func (h *Hub) run(ctx context.Context, d store.Device, s *session) {
	for first := true; ; first = false {
		c, err := Dial(ctx, d, func(p modbus.Packet) { h.ev.Packet(d.ID, p) })
		if err != nil {
			if first {
				if h.set(d.ID, s, nil, live.Failed, err.Error()) {
					h.ev.Error(d.ID, "CONN", "", err.Error())
				}
				return
			}
			// Still down. The "connection lost" entry already says so.
		} else {
			if !h.set(d.ID, s, c, live.Online, "") {
				c.Close()
				return
			}
			h.poll(ctx, d, c)
			c.Close()
			if ctx.Err() != nil || !h.set(d.ID, s, nil, live.Failed, "Connection lost") {
				return
			}
			h.ev.Error(d.ID, "CONN", "", "Connection lost: closed by the device or network failure")
			if !d.AutoReconnect {
				return
			}
		}
		select {
		case <-time.After(h.ReconnectDelay):
		case <-ctx.Done():
			return
		}
	}
}

// poll sweeps the watches until the connection ends. The interval covers the
// whole sweep; a sweep that takes longer is followed by the next at once.
func (h *Hub) poll(ctx context.Context, d store.Device, c *modbus.Client) {
	for {
		start, read := time.Now(), false
		for _, w := range h.ev.Watches(d.ID) {
			if w.ManualOnly {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			read = true
			h.fetch(ctx, c, w)
		}
		wait := time.Duration(d.PollIntervalMs)*time.Millisecond - time.Since(start)
		if !read {
			wait = max(wait, 50*time.Millisecond) // nothing to read: do not spin
		}
		t := time.NewTimer(max(wait, 0))
		select {
		case <-t.C:
		case <-c.Done():
			t.Stop()
			return
		case <-ctx.Done():
			t.Stop()
			return
		}
		select { // a zero wait must still notice a dropped connection
		case <-c.Done():
			return
		default:
		}
	}
}

func (h *Hub) fetch(ctx context.Context, c *modbus.Client, w store.Watch) {
	start := time.Now()
	raw, err := c.Read(ctx, byte(w.UnitID), w.FunctionCode, w.StartAddress-1, w.Quantity)
	took := time.Since(start)
	if errors.Is(err, modbus.ErrDisconnected) || ctx.Err() != nil {
		return // reported once by run
	}
	var now store.Watch
	for _, x := range h.ev.Watches(w.DeviceID) {
		if x.ID == w.ID {
			now = x
		}
	}
	if !now.SameRange(w) {
		return // edited or removed while the request was running
	}
	h.mu.Lock()
	r := h.readingLocked(w)
	r.total += took
	if err != nil {
		r.bad++
		r.err, r.raw = err.Error(), nil
	} else {
		r.ok++
		r.err, r.raw = "", raw
	}
	h.mu.Unlock()
	if err != nil {
		h.ev.Error(w.DeviceID, "POLL", w.Label(), err.Error())
	}
	h.ev.Result(w.ID)
}

// readingLocked returns the entry for a watch. Data read with another range is
// dropped, counters stay.
func (h *Hub) readingLocked(w store.Watch) *reading {
	r := h.results[w.ID]
	if r == nil {
		r = &reading{}
		h.results[w.ID] = r
	}
	if !r.spec.SameRange(w) {
		r.raw, r.err = nil, ""
	}
	r.spec = w
	return r
}

// Conn returns the state of a device.
func (h *Hub) Conn(id string) live.Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, ok := h.conns[id]; ok {
		return c
	}
	return live.Conn{State: live.Offline}
}

// View formats the last result of a watch.
func (h *Hub) View(w store.Watch) live.View {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.readingLocked(w)
	v := live.View{Error: r.err, Counters: [3]int{r.ok, r.bad, 0}}
	if n := r.ok + r.bad; n > 0 {
		v.Counters[2] = int((r.total / time.Duration(n)).Milliseconds())
	}
	if r.raw != nil {
		v.Cells = live.Cells(w, r.raw)
	}
	return v
}

// ResetCounters zeroes the counters of a watch.
func (h *Hub) ResetCounters(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.results[id]; r != nil {
		r.ok, r.bad, r.total = 0, 0, 0
	}
}

// Forget drops everything known about a watch.
func (h *Hub) Forget(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.results, id)
}

// Write writes registers or one coil at a 1-based address and reads the watch
// again so the window shows what the device now holds.
func (h *Hub) Write(w store.Watch, addr int, v []uint16) error {
	h.mu.Lock()
	var c *modbus.Client
	if s := h.sessions[w.DeviceID]; s != nil {
		c = s.client
	}
	h.mu.Unlock()
	if c == nil {
		return errors.New("device is not connected")
	}
	if len(v) == 0 || !w.Contains(addr) || !w.Contains(addr+len(v)-1) {
		return errors.New("address is outside this watch")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var err error
	switch w.FunctionCode {
	case modbus.ReadCoils:
		err = c.WriteCoil(ctx, byte(w.UnitID), addr-1, v[0] != 0)
	case modbus.ReadHolding:
		err = c.WriteRegs(ctx, byte(w.UnitID), addr-1, v)
	default:
		err = errors.New("this data is read-only")
	}
	if err != nil {
		return err
	}
	h.fetch(ctx, c, w)
	return nil
}
