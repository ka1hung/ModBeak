package scan

import (
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ka1hung/modbeak/internal/live"
	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/sim"
	"github.com/ka1hung/modbeak/internal/store"
)

// bench is a scanner and a simulator talking to each other.
type bench struct {
	*testing.T
	scan    *Hub
	sim     *sim.Hub
	simCfg  store.Simulator
	dev     store.Device
	scanLog *live.Log
	simLog  *live.Log

	mu      sync.Mutex
	watches []store.Watch
	results []string
	states  []string
}

func watch(id string, fc, addr, qty int) store.Watch {
	w := store.Watch{ID: id, DeviceID: "d", UnitID: 1, FunctionCode: fc, StartAddress: addr, Quantity: qty}
	w.Normalize()
	return w
}

func newBench(t *testing.T, ws ...store.Watch) *bench {
	t.Helper()
	b := &bench{T: t, watches: ws, scanLog: &live.Log{}, simLog: &live.Log{}}
	b.sim = sim.New(sim.Events{
		Changed: func(string) {}, Data: func(string) {},
		Packet: b.simLog.Packet, Error: func(s, src, w, m string) { b.simLog.Error(s, src, w, m) },
	})
	b.scan = New(Events{
		Watches: func(string) []store.Watch {
			b.mu.Lock()
			defer b.mu.Unlock()
			return slices.Clone(b.watches)
		},
		Changed: func(id string) {
			s := b.scan.Conn(id).State
			b.mu.Lock()
			defer b.mu.Unlock()
			b.states = append(b.states, s)
		},
		Result: func(w string) {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.results = append(b.results, w)
		},
		Packet: b.scanLog.Packet,
		Error:  func(d, src, w, m string) { b.scanLog.Error(d, src, w, m) },
	})
	b.scan.ReconnectDelay = 50 * time.Millisecond

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	b.simCfg = store.Simulator{Line: store.Line{ID: "s", Transport: "tcp", Host: "127.0.0.1", Port: port}}
	b.dev = store.Device{Line: store.Line{ID: "d", Transport: "tcp", Host: "127.0.0.1", Port: port},
		TimeoutMs: 200, PollIntervalMs: 30, AutoReconnect: true, SerializeRequests: true}
	b.sim.Add("s", nil)
	b.openRanges(watch("s3", 3, 1, 10), watch("s1", 1, 1, 10))
	t.Cleanup(func() { b.scan.Close(); b.sim.Close() })
	return b
}

func (b *bench) openRanges(ws ...store.Watch) {
	b.sim.Data("s").SetWatches(ws)
}

func (b *bench) setWatches(ws ...store.Watch) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.watches = ws
}

func (b *bench) until(what string, ok func() bool) {
	b.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	b.Fatalf("timed out waiting for %s; errors %+v", what, b.scanLog.Errors())
}

func (b *bench) state(s string) func() bool {
	return func() bool { return b.scan.Conn("d").State == s }
}

func TestPollOrderAndManual(t *testing.T) {
	manual := watch("w3", 3, 1, 1)
	manual.ManualOnly = true
	b := newBench(t, watch("w1", 3, 1, 1), watch("w2", 3, 5, 1), manual)
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("polls", func() bool { b.mu.Lock(); defer b.mu.Unlock(); return len(b.results) >= 6 })
	b.scan.Disconnect("d")
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, r := range b.results {
		if want := []string{"w1", "w2"}[i%2]; r != want {
			t.Fatalf("order %v", b.results)
		}
	}
}

func TestFailingWatchAndStats(t *testing.T) {
	bad, good := watch("bad", 3, 50, 2), watch("good", 3, 1, 2)
	b := newBench(t, bad, good)
	b.sim.Data("s").Set(1, 3, 1, []uint16{11, 22}, "")
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("results", func() bool { return b.scan.View(good).Counters[0] >= 2 && b.scan.View(bad).Counters[1] >= 2 })
	if v := b.scan.View(good); !slices.Equal(v.Cells, []string{"11", "22"}) || v.Counters[1] != 0 {
		t.Errorf("good %+v", v)
	}
	if v := b.scan.View(bad); v.Cells != nil || !strings.Contains(v.Error, "02") || v.Counters[0] != 0 {
		t.Errorf("bad %+v", v)
	}
	e := b.scanLog.Errors()[0]
	if e.Source != "POLL" || e.Watch != "FC03 50–51" {
		t.Errorf("%+v", e)
	}
	if e := b.simLog.Errors()[0]; e.Source != "EXC" || e.Watch != "FC03 50–51" {
		t.Errorf("%+v", e)
	}
	// Another format shows the same data without a new read.
	b.scan.Disconnect("d")
	good.Format = "hex"
	if v := b.scan.View(good); !slices.Equal(v.Cells, []string{"0x000B", "0x0016"}) {
		t.Errorf("reformatted %+v", v)
	}
	// Another range must not show the old data.
	good.StartAddress = 3
	if v := b.scan.View(good); v.Cells != nil {
		t.Errorf("stale %+v", v)
	}
	b.scan.ResetCounters("good")
	if v := b.scan.View(good); v.Counters != [3]int{} {
		t.Errorf("counters %+v", v)
	}
}

func TestWrongUnitTimesOut(t *testing.T) {
	w := watch("w", 3, 1, 1)
	w.UnitID = 9
	b := newBench(t, w)
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("timeout", func() bool { return strings.Contains(strings.ToLower(b.scan.View(w).Error), "200 ms") })
	if !b.state(live.Online)() {
		t.Error("a timeout must not end the connection")
	}
}

func TestWrite(t *testing.T) {
	regs, coils, input := watch("r", 3, 1, 4), watch("c", 1, 1, 4), watch("i", 4, 1, 4)
	regs.ManualOnly, coils.ManualOnly, input.ManualOnly = true, true, true
	b := newBench(t, regs, coils, input)
	if err := b.scan.Write(regs, 1, []uint16{1}); err == nil {
		t.Error("wrote while offline")
	}
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("online", b.state(live.Online))
	for _, x := range []struct {
		w    store.Watch
		addr int
		v    []uint16
		want []string
	}{
		{regs, 2, []uint16{7}, []string{"0", "7", "0", "0"}},
		{regs, 3, []uint16{8, 9}, []string{"0", "7", "8", "9"}},
		{coils, 2, []uint16{1}, []string{"FALSE", "TRUE", "FALSE", "FALSE"}},
	} {
		if err := b.scan.Write(x.w, x.addr, x.v); err != nil {
			t.Fatal(err)
		}
		if v := b.scan.View(x.w); !slices.Equal(v.Cells, x.want) {
			t.Errorf("%v, want %v", v.Cells, x.want)
		}
	}
	if b.scan.Write(regs, 4, []uint16{1, 2}) == nil || b.scan.Write(input, 1, []uint16{1}) == nil {
		t.Error("invalid write accepted")
	}
	// The COMM view of the window shows the write and its answer on both sides.
	for _, side := range []struct {
		log *live.Log
		dev string
		sim bool
	}{{b.scanLog, "d", false}, {b.simLog, "s", true}} {
		w := coils
		w.DeviceID = side.dev
		rows, _ := side.log.Comm(w, side.sim, 0)
		if len(rows) != 4 || !strings.Contains(rows[0].Summary, "FC=05") || rows[0].TX == side.sim || rows[1].TX != side.sim {
			t.Errorf("%s: %+v", side.dev, rows)
		}
		if more, _ := side.log.Comm(w, side.sim, rows[2].Seq); len(more) != 1 {
			t.Errorf("after: %+v", more)
		}
	}
}

func TestReconnect(t *testing.T) {
	w := watch("w", 3, 1, 1)
	b := newBench(t, w)
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("data", func() bool { return b.scan.View(w).Counters[0] > 0 })
	b.sim.Stop("s")
	b.until("lost", b.state(live.Failed))
	time.Sleep(200 * time.Millisecond) // several failed attempts
	b.sim.Start(b.simCfg)
	b.until("reconnect", b.state(live.Online))
	n := b.scan.View(w).Counters[0]
	b.until("polling again", func() bool { return b.scan.View(w).Counters[0] > n })
	if e := b.scanLog.Errors(); len(e) != 1 || e[0].Source != "CONN" {
		t.Errorf("want one entry, got %+v", e)
	}
	// Disconnecting while down cancels the reconnect.
	b.sim.Stop("s")
	b.until("lost again", b.state(live.Failed))
	b.scan.Disconnect("d")
	b.sim.Start(b.simCfg)
	time.Sleep(150 * time.Millisecond)
	if !b.state(live.Offline)() {
		t.Error("reconnected after Disconnect")
	}
}

func TestNoAutoReconnect(t *testing.T) {
	b := newBench(t, watch("w", 3, 1, 1))
	b.dev.AutoReconnect = false
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("online", b.state(live.Online))
	b.sim.Stop("s")
	b.until("lost", b.state(live.Failed))
	b.sim.Start(b.simCfg)
	time.Sleep(150 * time.Millisecond)
	if !b.state(live.Failed)() {
		t.Error("reconnected")
	}
}

func TestFirstConnectFails(t *testing.T) {
	b := newBench(t, watch("w", 3, 1, 1))
	b.scan.Connect(b.dev) // nothing is listening
	b.until("failure", b.state(live.Failed))
	if e := b.scanLog.Errors(); len(e) != 1 || b.scan.Conn("d").Error == "" {
		t.Errorf("%+v", e)
	}
}

func TestEditWhilePolling(t *testing.T) {
	w := watch("w", 3, 1, 1)
	b := newBench(t, w)
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("data", func() bool { return b.scan.View(w).Cells != nil })
	w.StartAddress, w.Quantity = 4, 3
	b.setWatches(w)
	b.until("new range", func() bool { return len(b.scan.View(w).Cells) == 3 })
}

func TestSimulatorPortInUse(t *testing.T) {
	b := newBench(t)
	b.sim.Start(b.simCfg)
	b.sim.Add("s2", nil)
	c := b.simCfg
	c.ID = "s2"
	b.sim.Start(c)
	if s := b.sim.Conn("s2"); s.State != live.Failed || !strings.Contains(s.Error, "already used") {
		t.Errorf("%+v", s)
	}
}

func TestSimulatorClients(t *testing.T) {
	b := newBench(t)
	b.sim.Start(b.simCfg)
	d2 := b.dev
	d2.ID = "d2"
	b.scan.Connect(b.dev)
	b.scan.Connect(d2)
	clients := func(n int) func() bool { return func() bool { return b.sim.Conn("s").Clients == n } }
	b.until("two clients", clients(2))
	b.scan.Disconnect("d2")
	b.until("one client", clients(1))
}

func TestRTU(t *testing.T) {
	regs, coils := watch("r", 3, 1, 10), watch("c", 1, 1, 10)
	b := newBench(t, regs, coils)
	m, s := net.Pipe()
	b.sim.OpenSerial = func(modbus.SerialConfig) (io.ReadWriteCloser, error) { return s, nil }
	old := openSerial
	openSerial = func(modbus.SerialConfig) (io.ReadWriteCloser, error) { return m, nil }
	defer func() { b.scan.Close(); openSerial = old }()
	b.simCfg.Transport, b.dev.Transport = "rtu", "rtu"
	b.simCfg.BaudRate, b.dev.BaudRate = 115200, 115200
	b.dev.AutoReconnect = false
	b.sim.Data("s").Set(1, 3, 1, []uint16{1, 2}, "")
	b.sim.Start(b.simCfg)
	b.scan.Connect(b.dev)
	b.until("data", func() bool { return b.scan.View(regs).Cells != nil && b.scan.View(coils).Cells != nil })
	if err := b.scan.Write(regs, 3, []uint16{3, 4, 5}); err != nil {
		t.Fatal(err)
	}
	if v := b.scan.View(regs); !slices.Equal(v.Cells[:5], []string{"1", "2", "3", "4", "5"}) {
		t.Errorf("%v", v.Cells)
	}
	if err := b.scan.Write(coils, 3, []uint16{1}); err != nil {
		t.Fatal(err)
	}
	if v := b.scan.View(coils); v.Cells[2] != "TRUE" {
		t.Errorf("%v", v.Cells)
	}
	if v := b.scan.View(regs); v.Counters[1] != 0 {
		t.Errorf("errors: %+v", b.scanLog.Errors())
	}
}
