package app

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ka1hung/modbeak/internal/live"
	"github.com/ka1hung/modbeak/internal/store"
)

// window replays the events the way the frontend does.
type window struct {
	mu     sync.Mutex
	state  State
	errs   []live.Error
	notice []string
}

func (w *window) emit(name string, data any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch name {
	case EventConfig:
		w.state = data.(State)
	case EventUpdate:
		u := data.(Update)
		for k, v := range u.Conns {
			w.state.Conns[k] = v
		}
		for k, v := range u.Views {
			w.state.Views[k] = v
		}
		w.errs = append(w.errs, u.Errors...)
	case EventNotice:
		w.notice = append(w.notice, data.(string))
	}
}

func (w *window) until(t *testing.T, what string, ok func(State) bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		w.mu.Lock()
		done := ok(w.state)
		w.mu.Unlock()
		if done {
			return
		}
	}
	t.Fatalf("timed out waiting for %s: %+v %+v", what, w.state, w.errs)
}

func start(t *testing.T, dir string) (*Service, *window) {
	t.Helper()
	w := &window{state: State{Conns: map[string]live.Conn{}, Views: map[string]live.View{}}}
	s, err := NewService(dir, w.emit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.ServiceShutdown() })
	w.state = s.Startup().State
	return s, w
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func freePort() int {
	l := must(net.Listen("tcp", "127.0.0.1:0"))
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// pair sets up a simulator and a device that reads it.
func pair(s *Service) (dev, sim, devW, simW string) {
	line := store.Line{Transport: "tcp", Host: "127.0.0.1", Port: freePort()}
	sim = must(s.SaveSimulator(store.Simulator{Line: line}))
	dev = must(s.SaveDevice(store.Device{Line: line, TimeoutMs: 500, PollIntervalMs: 50, SerializeRequests: true, AutoReconnect: true}))
	w := store.Watch{UnitID: 1, FunctionCode: 3, StartAddress: 1, Quantity: 4, Format: "u16"}
	w.DeviceID = sim
	simW = must(s.SaveWatch(w))
	w.DeviceID = dev
	devW = must(s.SaveWatch(w))
	return
}

func cell(w string, i int, want string) func(State) bool {
	return func(s State) bool { v := s.Views[w]; return len(v.Cells) > i && v.Cells[i] == want }
}

func TestScanAndSimulatorShareValues(t *testing.T) {
	s, w := start(t, t.TempDir())
	dev, sim, devW, simW := pair(s)
	if err := s.Connect(sim); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(dev); err != nil {
		t.Fatal(err)
	}
	w.until(t, "online", func(st State) bool {
		return st.Conns[dev].State == live.Online && st.Conns[sim].Clients == 1
	})
	if err := s.Write(simW, 2, "77", ""); err != nil {
		t.Fatal(err)
	}
	w.until(t, "simulator value in scan", cell(devW, 1, "77"))
	if err := s.Write(devW, 3, "88", ""); err != nil {
		t.Fatal(err)
	}
	w.until(t, "scan value in simulator", cell(simW, 2, "88"))
	if err := s.Write(simW, 4, "5", "inc"); err != nil {
		t.Fatal(err)
	}
	w.until(t, "automatic value", cell(devW, 3, "6"))
	if s.Write(devW, 1, "99999", "") == nil || s.Write(devW, 5, "1", "") == nil || s.Write("x", 1, "1", "") == nil {
		t.Error("invalid write accepted")
	}

	// A hidden exception: the simulator window shrinks, the device keeps asking.
	x := w.state.Watches[0]
	x.Quantity = 2
	must(s.SaveWatch(x))
	w.until(t, "read error", func(st State) bool { return strings.Contains(st.Views[devW].Error, "02") })
	w.mu.Lock()
	src := map[string]bool{}
	for _, e := range w.errs {
		src[e.DeviceID+e.Source] = true
	}
	w.mu.Unlock()
	if !src[dev+"POLL"] || !src[sim+"EXC"] {
		t.Errorf("errors %v", src)
	}
	if f := s.Comm(devW, 0); len(f.Rows) == 0 {
		t.Error("no packets")
	}

	// Renaming keeps the connection, another port does not.
	d := s.app.state().Devices[0]
	d.Name = "Renamed"
	must(s.SaveDevice(d))
	if s.app.conn(dev).State != live.Online {
		t.Error("renaming disconnected")
	}
	d.Port++
	must(s.SaveDevice(d))
	if s.app.conn(dev).State != live.Offline {
		t.Error("still connected to the old port")
	}
}

func TestFormatChangeNeedsNoRead(t *testing.T) {
	s, w := start(t, t.TempDir())
	_, sim, _, simW := pair(s)
	must(0, s.Write(simW, 1, "255", ""))
	x := must(s.app.watch(simW))
	x.Format = "hex"
	must(s.SaveWatch(x))
	w.until(t, "hex", cell(simW, 0, "0x00FF"))
	x.Format = "f32be"
	must(s.SaveWatch(x))
	must(0, s.Write(simW, 1, "1.5", "inc")) // two registers: auto is ignored
	w.until(t, "float", cell(simW, 0, "1.500000"))
	if v := s.app.view(x); v.Auto != nil {
		t.Errorf("auto %v", v.Auto)
	}
	s.Remove(sim)
	w.until(t, "removal", func(st State) bool { return len(st.Simulators) == 0 && len(st.Watches) == 1 })
}

func TestPersistence(t *testing.T) {
	dir := t.TempDir()
	s, _ := start(t, dir)
	dev, sim, devW, simW := pair(s)
	must(0, s.Connect(sim))
	must(0, s.Connect(dev))
	must(0, s.Write(simW, 1, "42", "rnd"))
	for end := time.Now().Add(3 * time.Second); s.Write(devW, 2, "43", "") != nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not connected")
		}
	}
	s.SaveUI(store.UI{Theme: "light", SidebarWidth: 300, AllDevices: true})
	_ = s.ServiceShutdown()

	s, w := start(t, dir)
	st := s.Startup()
	if st.UI.Theme != "light" || !st.UI.AllDevices || len(st.State.Watches) != 2 {
		t.Errorf("%+v", st)
	}
	if !cell(simW, 1, "43")(w.state) { // written by the client
		t.Errorf("%+v", w.state.Views[simW])
	}
	if w.state.Views[simW].Auto[1] != "rnd" {
		t.Errorf("auto lost: %+v", w.state.Views[simW])
	}
}

func TestExportImport(t *testing.T) {
	s, _ := start(t, t.TempDir())
	_, _, _, simW := pair(s)
	must(0, s.Write(simW, 1, "42", ""))
	path := filepath.Join(t.TempDir(), "out.json")
	must(s.app.export(path))
	if b := must(os.ReadFile(path)); strings.Contains(string(b), `"ui"`) {
		t.Error("interface settings exported")
	}
	s2, w2 := start(t, t.TempDir())
	must(s2.SaveDevice(store.Device{Line: store.Line{Host: "old"}}))
	s2.SaveUI(store.UI{Theme: "light"})
	msg := must(s2.app.importFile(path))
	if msg != "Imported 1 devices, 1 simulators, 2 watches" || len(w2.state.Devices) != 1 || w2.state.Devices[0].Host != "127.0.0.1" {
		t.Errorf("%q %+v", msg, w2.state)
	}
	if !cell(simW, 0, "42")(w2.state) || s2.app.ui().Theme != "light" {
		t.Error("values or theme lost")
	}
	// The same file again: ids are equal, values must come from the file.
	must(0, s2.Write(simW, 1, "1", ""))
	must(s2.app.importFile(path))
	if !cell(simW, 0, "42")(w2.state) {
		t.Errorf("%+v", w2.state.Views[simW])
	}
	if _, err := s2.app.importFile(filepath.Join(t.TempDir(), "none")); err == nil || len(w2.state.Devices) != 1 {
		t.Error("failed import changed something")
	}
}

func TestDeviceTestButton(t *testing.T) {
	s, _ := start(t, t.TempDir())
	dev, sim, _, _ := pair(s)
	d, _ := s.app.find(dev)
	d.TimeoutMs = 300
	if _, err := s.TestDevice(*d); err == nil {
		t.Error("nothing is listening")
	}
	must(0, s.Connect(sim))
	if m, err := s.TestDevice(*d); err != nil || !strings.HasPrefix(m, "OK · ") {
		t.Errorf("%q %v", m, err)
	}
	if _, err := s.SaveDevice(store.Device{}); err == nil {
		t.Error("device without a host saved")
	}
}

func TestConcurrentUse(t *testing.T) {
	s, _ := start(t, t.TempDir())
	dev, sim, devW, simW := pair(s)
	must(0, s.Connect(sim))
	must(0, s.Connect(dev))
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for j := range 40 {
				_ = s.Write(simW, 1+i, fmt.Sprint(j), "")
				_ = s.Write(devW, 1+i, fmt.Sprint(j), "")
				x, _ := s.app.watch(devW)
				x.Format = []string{"u16", "hex"}[j%2]
				_, _ = s.SaveWatch(x)
				s.Comm(devW, 0)
				s.ResetCounters([]string{devW, simW})
				if i == 0 && j%10 == 9 {
					s.Disconnect(sim)
					_ = s.Connect(sim)
				}
			}
		})
	}
	wg.Wait()
	if !slices.ContainsFunc(s.app.state().Watches, func(w store.Watch) bool { return w.ID == devW }) {
		t.Error("watch lost")
	}
}
