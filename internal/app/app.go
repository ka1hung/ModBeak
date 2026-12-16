// Package app is the service the window talks to.
package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ka1hung/modbeak/internal/live"
	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/scan"
	"github.com/ka1hung/modbeak/internal/sim"
	"github.com/ka1hung/modbeak/internal/store"
)

// Version is replaced by the release build.
var Version = "v2.0.0-dev"

// Event names.
const (
	// EventConfig carries State after devices or watches changed.
	EventConfig = "config"
	// EventUpdate carries Update, at most ten times per second.
	EventUpdate = "update"
	// EventNotice carries a message for the user.
	EventNotice = "notice"
)

// State is everything the window shows except the logs.
type State struct {
	Devices    []store.Device       `json:"devices"`
	Simulators []store.Simulator    `json:"simulators"` // without data
	Watches    []store.Watch        `json:"watches"`
	Conns      map[string]live.Conn `json:"conns"`
	Views      map[string]live.View `json:"views"`
}

// Update holds what changed since the previous one.
type Update struct {
	Conns  map[string]live.Conn `json:"conns"`
	Views  map[string]live.View `json:"views"`
	Errors []live.Error         `json:"errors"`  // new entries
	Packet uint64               `json:"packets"` // number of the newest packet
}

// Startup is read once when the window opens.
type Startup struct {
	Version  string       `json:"version"`
	Instance int          `json:"instance"`
	Notice   string       `json:"notice"`
	UI       store.UI     `json:"ui"`
	State    State        `json:"state"`
	Errors   []live.Error `json:"errors"`
}

// App implements the service.
type App struct {
	emit func(name string, data any)
	file *store.File
	scan *scan.Hub
	sim  *sim.Hub
	log  live.Log

	mu     sync.Mutex // guards cfg, notice and save
	cfg    *store.Config
	notice string
	save   *time.Timer
	saveMu sync.Mutex // one writer at a time

	dirtyMu sync.Mutex
	conns   map[string]bool
	views   map[string]bool // watch ids
	errs    []live.Error
	packet  uint64

	emitMu sync.Mutex // keeps config and update events in order
	stop   chan struct{}
	once   sync.Once
}

// New loads the config in dir. emit sends events to the window.
func New(dir string, emit func(name string, data any)) (*App, error) {
	f, err := store.Open(dir)
	if err != nil {
		return nil, err
	}
	cfg, notice, err := f.Load()
	if err != nil {
		f.Close()
		return nil, err
	}
	if cfg.UI == nil {
		ui := store.DefaultUI()
		cfg.UI = &ui
	}
	a := &App{emit: emit, file: f, cfg: cfg, notice: notice, conns: map[string]bool{}, views: map[string]bool{}, stop: make(chan struct{})}
	a.scan = scan.New(scan.Events{
		Watches: a.watchesOf, Changed: a.connChanged, Result: a.viewChanged, Packet: a.log.Packet, Error: a.logError,
	})
	a.sim = sim.New(sim.Events{
		Changed: a.connChanged, Data: a.simChanged, Packet: a.log.Packet, Error: a.logError,
	})
	a.syncSims()
	go a.flushLoop()
	return a, nil
}

// instance is 1 for the first running program, 2 for the second and so on.
func (a *App) instance() int { return a.file.Instance }

// ui returns the saved interface settings.
func (a *App) ui() store.UI {
	a.mu.Lock()
	defer a.mu.Unlock()
	return *a.cfg.UI
}

// close ends all connections and saves.
func (a *App) close() {
	a.once.Do(func() {
		close(a.stop)
		a.scan.Close()
		a.sim.Close()
		a.mu.Lock()
		if a.save != nil {
			a.save.Stop()
		}
		a.mu.Unlock()
		a.saveNow()
		a.file.Close()
	})
}

// --- events from the hubs -------------------------------------------------

func (a *App) watchesOf(id string) []store.Watch {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []store.Watch
	for _, w := range a.cfg.Watches {
		if w.DeviceID == id {
			out = append(out, w)
		}
	}
	return out
}

func (a *App) connChanged(id string) {
	a.dirtyMu.Lock()
	defer a.dirtyMu.Unlock()
	a.conns[id] = true
}

func (a *App) viewChanged(id string) {
	a.dirtyMu.Lock()
	defer a.dirtyMu.Unlock()
	a.views[id] = true
}

func (a *App) simChanged(id string) {
	for _, w := range a.watchesOf(id) {
		a.viewChanged(w.ID)
	}
}

func (a *App) logError(device, source, watch, message string) {
	e := a.log.Error(device, source, watch, message)
	a.dirtyMu.Lock()
	defer a.dirtyMu.Unlock()
	a.errs = append(a.errs, e)
}

func (a *App) flushLoop() {
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
			a.flush()
		}
	}
}

// flush sends what changed since the last call.
func (a *App) flush() {
	a.emitMu.Lock()
	defer a.emitMu.Unlock()
	a.dirtyMu.Lock()
	conns, views, errs := a.conns, a.views, a.errs
	seq := a.log.Seq()
	if len(conns)+len(views)+len(errs) == 0 && seq == a.packet {
		a.dirtyMu.Unlock()
		return
	}
	a.conns, a.views, a.errs, a.packet = map[string]bool{}, map[string]bool{}, nil, seq
	a.dirtyMu.Unlock()

	u := Update{Conns: map[string]live.Conn{}, Views: map[string]live.View{}, Errors: append([]live.Error{}, errs...), Packet: seq}
	for id := range conns {
		u.Conns[id] = a.conn(id)
	}
	a.mu.Lock()
	ws := append([]store.Watch(nil), a.cfg.Watches...)
	a.mu.Unlock()
	for _, w := range ws {
		if views[w.ID] {
			u.Views[w.ID] = a.view(w)
		}
	}
	a.emit(EventUpdate, u)
}

func (a *App) isSim(id string) bool { return a.sim.Data(id) != nil }

func (a *App) conn(id string) live.Conn {
	if a.isSim(id) {
		return a.sim.Conn(id)
	}
	return a.scan.Conn(id)
}

func (a *App) view(w store.Watch) live.View {
	if a.isSim(w.DeviceID) {
		return a.sim.View(w)
	}
	return a.scan.View(w)
}

// --- config ----------------------------------------------------------------

// syncSims makes the simulators match the config.
func (a *App) syncSims() {
	a.mu.Lock()
	sims := append([]store.Simulator(nil), a.cfg.Simulators...)
	a.mu.Unlock()
	for _, s := range sims {
		a.sim.Add(s.ID, s.Data)
		a.sim.Data(s.ID).SetWatches(a.watchesOf(s.ID))
	}
}

// changed tells the window about a new config and schedules a save.
func (a *App) changed() {
	a.syncSims()
	a.saveLater()
	a.emitMu.Lock()
	defer a.emitMu.Unlock()
	a.emit(EventConfig, a.state())
}

func (a *App) state() State {
	a.mu.Lock()
	s := State{
		Devices: append([]store.Device{}, a.cfg.Devices...), Simulators: append([]store.Simulator{}, a.cfg.Simulators...),
		Watches: append([]store.Watch{}, a.cfg.Watches...), Conns: map[string]live.Conn{}, Views: map[string]live.View{},
	}
	a.mu.Unlock()
	for _, d := range s.Devices {
		s.Conns[d.ID] = a.scan.Conn(d.ID)
	}
	for i := range s.Simulators {
		s.Simulators[i].Data = []store.Cell{}
		s.Conns[s.Simulators[i].ID] = a.sim.Conn(s.Simulators[i].ID)
	}
	for _, w := range s.Watches {
		s.Views[w.ID] = a.view(w)
	}
	return s
}

func (a *App) saveLater() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.save == nil {
		a.save = time.AfterFunc(400*time.Millisecond, a.saveNow)
		return
	}
	a.save.Reset(400 * time.Millisecond)
}

// snapshot is the config including the simulators' current values.
func (a *App) snapshot() store.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := *a.cfg
	ui := *a.cfg.UI
	c.UI = &ui
	c.Devices = append([]store.Device{}, c.Devices...)
	c.Watches = append([]store.Watch{}, c.Watches...)
	c.Simulators = append([]store.Simulator{}, c.Simulators...)
	for i, s := range c.Simulators {
		if d := a.sim.Data(s.ID); d != nil {
			c.Simulators[i].Data = d.Cells()
		}
	}
	return c
}

func (a *App) saveNow() {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	c := a.snapshot()
	if err := a.file.Save(&c); err != nil {
		a.emit(EventNotice, "Could not save the config: "+err.Error())
	}
}

var errGone = errors.New("no longer exists")

// find returns the device or simulator with this id.
func (a *App) find(id string) (d *store.Device, s *store.Simulator) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, x := range a.cfg.Devices {
		if x.ID == id {
			return &x, nil
		}
	}
	for _, x := range a.cfg.Simulators {
		if x.ID == id {
			return nil, &x
		}
	}
	return nil, nil
}

func (a *App) watch(id string) (store.Watch, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, w := range a.cfg.Watches {
		if w.ID == id {
			return w, nil
		}
	}
	return store.Watch{}, fmt.Errorf("watch %w", errGone)
}

// test dials a device and reports the time it took.
func test(d store.Device) (string, error) {
	start := time.Now()
	c, err := scan.Dial(context.Background(), d, func(modbus.Packet) {})
	if err != nil {
		return "", err
	}
	c.Close()
	return fmt.Sprintf("OK · %dms", time.Since(start).Milliseconds()), nil
}
