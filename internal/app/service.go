package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ka1hung/modbeak/internal/codec"
	"github.com/ka1hung/modbeak/internal/live"
	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/store"
)

// Service holds the methods the window can call.
type Service struct {
	app *App
}

// NewService opens the config folder.
func NewService(dir string, emit func(name string, data any)) (*Service, error) {
	a, err := New(dir, emit)
	if err != nil {
		return nil, err
	}
	return &Service{a}, nil
}

// ServiceShutdown is called by Wails when the program ends.
func (s *Service) ServiceShutdown() error {
	s.app.close()
	return nil
}

// Title is the window title, numbered from the second program on.
func Title(s *Service) string {
	if n := s.app.instance(); n > 1 {
		return fmt.Sprintf("ModBeak #%d", n)
	}
	return "ModBeak"
}

// Theme returns the saved theme, dark or light.
func Theme(s *Service) string { return s.app.ui().Theme }

// Startup returns everything the window needs to draw itself.
func (s *Service) Startup() Startup {
	a := s.app
	a.mu.Lock()
	notice := a.notice
	a.notice = ""
	a.mu.Unlock()
	return Startup{Version: Version, Instance: a.instance(), Notice: notice, UI: a.ui(), State: a.state(), Errors: a.log.Errors()}
}

// SaveUI stores interface settings.
func (s *Service) SaveUI(ui store.UI) {
	s.app.mu.Lock()
	s.app.cfg.UI = &ui
	s.app.mu.Unlock()
	s.app.saveLater()
}

// SaveDevice adds or updates a device and returns its id. A connection whose
// settings changed is closed.
func (s *Service) SaveDevice(d store.Device) (string, error) {
	a := s.app
	d.Normalize()
	if err := checkLine(d.Line); err != nil {
		return "", err
	}
	a.mu.Lock()
	i := slices.IndexFunc(a.cfg.Devices, func(x store.Device) bool { return x.ID == d.ID })
	reset := false
	if i < 0 {
		a.cfg.Devices = append(slices.Clone(a.cfg.Devices), d)
	} else {
		old := a.cfg.Devices[i]
		old.Name = d.Name
		reset = old != d
		a.cfg.Devices = slices.Clone(a.cfg.Devices)
		a.cfg.Devices[i] = d
	}
	a.mu.Unlock()
	if reset {
		a.scan.Disconnect(d.ID)
	}
	a.changed()
	return d.ID, nil
}

// SaveSimulator adds or updates a simulator and returns its id. A running one
// whose settings changed is stopped. Its values are not touched.
func (s *Service) SaveSimulator(m store.Simulator) (string, error) {
	a := s.app
	m.Normalize()
	if err := checkLine(m.Line); err != nil {
		return "", err
	}
	a.mu.Lock()
	i := slices.IndexFunc(a.cfg.Simulators, func(x store.Simulator) bool { return x.ID == m.ID })
	reset := false
	a.cfg.Simulators = slices.Clone(a.cfg.Simulators)
	if i < 0 {
		m.Data = []store.Cell{}
		a.cfg.Simulators = append(a.cfg.Simulators, m)
	} else {
		old := a.cfg.Simulators[i]
		m.Data = old.Data
		old.Name = m.Name
		reset = old.Line != m.Line
		a.cfg.Simulators[i] = m
	}
	a.mu.Unlock()
	if reset {
		a.sim.Stop(m.ID)
	}
	a.changed()
	return m.ID, nil
}

func checkLine(l store.Line) error {
	if l.Transport == "rtu" && l.SerialPort == "" {
		return errors.New("Select a serial port") //nolint:staticcheck // shown to the user as is
	}
	if l.Transport == "tcp" && l.Host == "" {
		return errors.New("Enter a host") //nolint:staticcheck // shown to the user as is
	}
	return nil
}

// Remove deletes a device or simulator and its watches.
func (s *Service) Remove(id string) {
	a := s.app
	isSim := a.isSim(id)
	watches := a.watchesOf(id)
	a.mu.Lock()
	a.cfg.Devices = slices.DeleteFunc(slices.Clone(a.cfg.Devices), func(x store.Device) bool { return x.ID == id })
	a.cfg.Simulators = slices.DeleteFunc(slices.Clone(a.cfg.Simulators), func(x store.Simulator) bool { return x.ID == id })
	a.cfg.Watches = slices.DeleteFunc(slices.Clone(a.cfg.Watches), func(x store.Watch) bool { return x.DeviceID == id })
	a.mu.Unlock()
	if isSim {
		a.sim.Remove(id)
	} else {
		a.scan.Disconnect(id)
	}
	for _, w := range watches {
		a.scan.Forget(w.ID)
	}
	a.log.ClearErrors(id)
	a.changed()
}

// SaveWatch adds or updates a watch and returns its id.
func (s *Service) SaveWatch(w store.Watch) (string, error) {
	a := s.app
	w.Normalize()
	if d, m := a.find(w.DeviceID); d == nil && m == nil {
		return "", fmt.Errorf("device %w", errGone)
	}
	a.mu.Lock()
	i := slices.IndexFunc(a.cfg.Watches, func(x store.Watch) bool { return x.ID == w.ID })
	a.cfg.Watches = slices.Clone(a.cfg.Watches)
	if i < 0 {
		a.cfg.Watches = append(a.cfg.Watches, w)
	} else {
		a.cfg.Watches[i] = w
	}
	a.mu.Unlock()
	a.changed()
	return w.ID, nil
}

// RemoveWatch deletes a watch.
func (s *Service) RemoveWatch(id string) {
	a := s.app
	a.mu.Lock()
	a.cfg.Watches = slices.DeleteFunc(slices.Clone(a.cfg.Watches), func(x store.Watch) bool { return x.ID == id })
	a.mu.Unlock()
	a.scan.Forget(id)
	a.changed()
}

// Connect connects a device or starts a simulator.
func (s *Service) Connect(id string) error {
	switch d, m := s.app.find(id); {
	case d != nil:
		s.app.scan.Connect(*d)
	case m != nil:
		s.app.sim.Start(*m)
	default:
		return fmt.Errorf("device %w", errGone)
	}
	return nil
}

// Disconnect disconnects a device or stops a simulator.
func (s *Service) Disconnect(id string) {
	if s.app.isSim(id) {
		s.app.sim.Stop(id)
		s.app.saveLater() // keep what clients wrote
		return
	}
	s.app.scan.Disconnect(id)
}

// TestDevice opens and closes a connection, e.g. "OK · 12ms".
func (s *Service) TestDevice(d store.Device) (string, error) {
	d.Normalize()
	if err := checkLine(d.Line); err != nil {
		return "", err
	}
	if s.app.scan.Conn(d.ID).State == live.Online && d.Transport == "rtu" {
		return "", errors.New("the port is in use by this device; disconnect it first")
	}
	return test(d)
}

// Check returns why a text cannot be written in a format, empty if it can.
func (s *Service) Check(format string, asciiChars int, text string) string {
	if _, err := codec.Encode(format, asciiChars, text); err != nil {
		return err.Error()
	}
	return ""
}

// Write stores a value at an address: on the device, or in the simulator. auto
// is "", "inc" or "rnd" and applies to simulated registers only.
func (s *Service) Write(watchID string, addr int, text, auto string) error {
	a := s.app
	w, err := a.watch(watchID)
	if err != nil {
		return err
	}
	v, err := codec.Encode(w.Format, w.ASCIICharsPerRow, text)
	if err != nil {
		return err
	}
	if !a.isSim(w.DeviceID) {
		err := a.scan.Write(w, addr, v)
		a.flush()
		return err
	}
	if !w.Contains(addr) || !w.Contains(addr+len(v)-1) {
		return errors.New("address is outside this watch")
	}
	if w.Bits() || codec.Width(w.Format, w.ASCIICharsPerRow) > 1 {
		auto = ""
	}
	a.sim.Data(w.DeviceID).Set(w.UnitID, w.FunctionCode, addr, v, auto)
	a.simChanged(w.DeviceID)
	a.saveLater()
	a.flush()
	return nil
}

// ResetCounters zeroes the counters of the given watches.
func (s *Service) ResetCounters(watchIDs []string) {
	for _, id := range watchIDs {
		if w, err := s.app.watch(id); err == nil {
			if d := s.app.sim.Data(w.DeviceID); d != nil {
				d.ResetCounters(id)
				s.app.simChanged(w.DeviceID) // EXC is shared by all its windows
			} else {
				s.app.scan.ResetCounters(id)
			}
			s.app.viewChanged(id)
		}
	}
	s.app.flush()
}

// ClearErrors empties the error log of a device.
func (s *Service) ClearErrors(deviceID string) {
	a := s.app
	a.flush() // entries not sent yet must not show up after clearing
	a.log.ClearErrors(deviceID)
}

// Frames is a part of the packet log.
type Frames struct {
	Rows  []live.Row `json:"rows"`
	First uint64     `json:"first"` // rows older than this are gone
}

// Comm returns the packets of a watch that are newer than after.
func (s *Service) Comm(watchID string, after uint64) Frames {
	w, err := s.app.watch(watchID)
	if err != nil {
		return Frames{Rows: []live.Row{}}
	}
	rows, first := s.app.log.Comm(w, s.app.isSim(w.DeviceID), after)
	return Frames{rows, first}
}

// Ports lists the serial ports of this computer.
func (s *Service) Ports() ([]modbus.PortInfo, error) { return modbus.ListPorts() }

// Export asks for a file and writes devices, simulators and watches to it.
// It returns a message, or an empty string if the user cancelled.
func (s *Service) Export() (string, error) {
	path, err := application.Get().Dialog.SaveFile().
		SetFilename("modbeak_config.json").AddFilter("JSON", "*.json").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", notCancelled(err)
	}
	if filepath.Ext(path) == "" {
		path += ".json"
	}
	return s.app.export(path)
}

// notCancelled drops the error Windows returns when the user closes a file
// dialog. Wails keeps its type in an internal package, hence the text.
func notCancelled(err error) error {
	if err != nil && strings.Contains(err.Error(), "cancelled by user") {
		return nil
	}
	return err
}

func (a *App) export(path string) (string, error) {
	c := a.snapshot()
	c.UI = nil
	if err := store.Write(path, &c); err != nil {
		return "", err
	}
	return "Exported to " + path, nil
}

// Import asks for a file and replaces devices, simulators and watches with its
// content. It returns a message, or an empty string if the user cancelled.
func (s *Service) Import() (string, error) {
	path, err := application.Get().Dialog.OpenFile().CanChooseFiles(true).AddFilter("JSON", "*.json").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", notCancelled(err)
	}
	return s.app.importFile(path)
}

func (a *App) importFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	c, err := store.Parse(b)
	if err != nil {
		return "", err
	}
	old := a.state()
	a.mu.Lock()
	c.UI = a.cfg.UI
	a.cfg = c
	a.mu.Unlock()
	for _, d := range old.Devices {
		a.scan.Disconnect(d.ID)
		a.log.ClearErrors(d.ID)
	}
	for _, m := range old.Simulators {
		a.sim.Remove(m.ID)
		a.log.ClearErrors(m.ID)
	}
	for _, w := range old.Watches {
		a.scan.Forget(w.ID)
	}
	a.changed()
	msg := fmt.Sprintf("Imported %d devices, %d watches", len(c.Devices), len(c.Watches))
	if n := len(c.Simulators); n > 0 {
		msg = fmt.Sprintf("Imported %d devices, %d simulators, %d watches", len(c.Devices), n, len(c.Watches))
	}
	return msg, nil
}
