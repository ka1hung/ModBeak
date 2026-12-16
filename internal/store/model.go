// Package store holds the configuration model and its file. The JSON layout is
// the one v1 writes, plus simulators.
package store

import (
	"crypto/rand"
	"encoding/json"
	"fmt"

	"github.com/ka1hung/modbeak/internal/codec"
	"github.com/ka1hung/modbeak/internal/modbus"
)

// Line is the endpoint part shared by devices and simulators.
type Line struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Transport  string `json:"transport"` // tcp or rtu
	Host       string `json:"host"`
	Port       int    `json:"port"`
	SerialPort string `json:"serialPort"`
	BaudRate   int    `json:"baudRate"`
	DataBits   int    `json:"dataBits"`
	StopBits   int    `json:"stopBits"`
	Parity     string `json:"parity"` // none, even or odd
}

// Device is a slave (TCP) or bus (RTU) the scanner connects to.
type Device struct {
	Line
	TimeoutMs         int  `json:"timeoutMs"`
	Retries           int  `json:"retries"` // unused, kept for v1 files
	PollIntervalMs    int  `json:"pollIntervalMs"`
	SerializeRequests bool `json:"serializeRequests"`
	AutoReconnect     bool `json:"autoReconnect"`
	MinRequestGapMs   int  `json:"minRequestGapMs"`
}

// Simulator answers requests for the ranges its watches open.
type Simulator struct {
	Line
	Data []Cell `json:"data"`
}

// Cell is one stored simulator value. Zero values without Auto are not stored.
type Cell struct {
	UnitID  int    `json:"unitId"`
	FC      int    `json:"functionCode"` // 1-4: the data area
	Address int    `json:"address"`      // 1-based
	Value   uint16 `json:"value"`
	Auto    string `json:"auto,omitempty"` // "", inc or rnd
}

// Watch is one window: a range on a device or simulator.
type Watch struct {
	ID               string `json:"id"`
	DeviceID         string `json:"deviceId"` // device or simulator id
	UnitID           int    `json:"unitId"`
	FunctionCode     int    `json:"functionCode"`
	StartAddress     int    `json:"startAddress"` // 1-based
	Quantity         int    `json:"quantity"`
	Format           string `json:"format"`
	ASCIICharsPerRow int    `json:"asciiCharsPerRow"`
	ManualOnly       bool   `json:"manualOnly"`
}

// UI holds interface settings. They are not exported.
type UI struct {
	Theme            string `json:"theme"` // dark or light
	SidebarWidth     int    `json:"sidebarWidth"`
	SidebarCollapsed bool   `json:"sidebarCollapsed"`
	AllDevices       bool   `json:"allDevices"`
}

// Config is the whole file.
type Config struct {
	Version      int             `json:"version"`
	Devices      []Device        `json:"devices"`
	Simulators   []Simulator     `json:"simulators"`
	Watches      []Watch         `json:"watches"`
	SavedLayouts json.RawMessage `json:"savedLayouts,omitempty"` // v1 data, passed through
	UI           *UI             `json:"ui,omitempty"`
}

// DefaultUI is used until the user changes something.
func DefaultUI() UI { return UI{Theme: "dark", SidebarWidth: 260} }

// Parse reads a v1 or v2 config and repairs out-of-range values.
func Parse(b []byte) (*Config, error) {
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("not a ModBeak config: %w", err)
	}
	if c.Devices == nil && c.Simulators == nil && c.Watches == nil {
		return nil, fmt.Errorf("not a ModBeak config: no devices or watches in it")
	}
	c.Normalize()
	return &c, nil
}

// Normalize fixes values and drops duplicates and watches without an owner.
func (c *Config) Normalize() {
	c.Version = 2
	owner := map[string]bool{}
	devs, sims, watches := []Device{}, []Simulator{}, []Watch{}
	for _, d := range c.Devices {
		d.Normalize()
		if !owner[d.ID] {
			owner[d.ID] = true
			devs = append(devs, d)
		}
	}
	for _, s := range c.Simulators {
		s.Normalize()
		if !owner[s.ID] {
			owner[s.ID] = true
			sims = append(sims, s)
		}
	}
	seen := map[string]bool{}
	for _, w := range c.Watches {
		w.Normalize()
		if owner[w.DeviceID] && !seen[w.ID] {
			seen[w.ID] = true
			watches = append(watches, w)
		}
	}
	c.Devices, c.Simulators, c.Watches = devs, sims, watches
}

// UnmarshalJSON applies the v1 defaults to missing fields.
func (d *Device) UnmarshalJSON(b []byte) error {
	type plain Device
	p := plain{Line: defaultLine(), TimeoutMs: 2000, Retries: 2, PollIntervalMs: 1000,
		SerializeRequests: true, AutoReconnect: true, MinRequestGapMs: 100}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*d = Device(p)
	return nil
}

// UnmarshalJSON applies defaults to missing fields.
func (s *Simulator) UnmarshalJSON(b []byte) error {
	type plain Simulator
	p := plain{Line: defaultLine()}
	p.Host, p.Port = "127.0.0.1", 1502
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = Simulator(p)
	return nil
}

func defaultLine() Line {
	return Line{Transport: "tcp", Port: 502, BaudRate: 9600, DataBits: 8, StopBits: 1, Parity: "none"}
}

func clamp(v *int, lo, hi int) { *v = min(max(*v, lo), hi) }

func (l *Line) normalize(fallback string) {
	if l.ID == "" {
		l.ID = NewID()
	}
	if l.Transport != "rtu" {
		l.Transport = "tcp"
	}
	clamp(&l.Port, 1, 65535)
	clamp(&l.BaudRate, 1, 4000000)
	clamp(&l.DataBits, 7, 8)
	clamp(&l.StopBits, 1, 2)
	if l.Parity != "even" && l.Parity != "odd" {
		l.Parity = "none"
	}
	if l.Name != "" {
		return
	}
	switch {
	case l.Transport == "tcp" && l.Host != "":
		l.Name = l.Host
	case l.Transport == "rtu" && l.SerialPort != "":
		l.Name = l.SerialPort
	default:
		l.Name = fallback
	}
}

// Normalize fixes out-of-range settings.
func (d *Device) Normalize() {
	d.normalize("Device")
	clamp(&d.TimeoutMs, 1, 600000)
	clamp(&d.PollIntervalMs, 0, 600000)
	clamp(&d.MinRequestGapMs, 0, 60000)
	if d.Transport == "rtu" {
		d.SerializeRequests = true
	}
}

// Normalize fixes out-of-range settings.
func (s *Simulator) Normalize() {
	s.normalize("Simulator")
	if s.Data == nil {
		s.Data = []Cell{}
	}
}

// Normalize fixes out-of-range settings.
func (w *Watch) Normalize() {
	if w.ID == "" {
		w.ID = NewID()
	}
	if w.FunctionCode < 1 || w.FunctionCode > 4 {
		w.FunctionCode = modbus.ReadHolding
	}
	limit := modbus.MaxReadRegs
	if w.Bits() {
		limit = modbus.MaxReadBits
	}
	clamp(&w.UnitID, 0, 255)
	clamp(&w.StartAddress, 1, 65536)
	clamp(&w.Quantity, 1, min(limit, 65537-w.StartAddress))
	w.Format = codec.Sanitize(w.Format, w.Bits())
	if w.ASCIICharsPerRow == 0 {
		w.ASCIICharsPerRow = 8
	}
	clamp(&w.ASCIICharsPerRow, 1, 250)
}

// Bits reports whether the watch shows coils or discrete inputs.
func (w Watch) Bits() bool { return modbus.IsBit(w.FunctionCode) }

// SameRange reports whether both watches read the same data.
func (w Watch) SameRange(o Watch) bool {
	return w.DeviceID == o.DeviceID && w.UnitID == o.UnitID && w.FunctionCode == o.FunctionCode &&
		w.StartAddress == o.StartAddress && w.Quantity == o.Quantity
}

// Contains reports whether a 1-based address lies in the watch.
func (w Watch) Contains(addr int) bool {
	return addr >= w.StartAddress && addr < w.StartAddress+w.Quantity
}

// Label is the short name used in logs, e.g. "FC03 1–50".
func (w Watch) Label() string {
	return fmt.Sprintf("FC%02d %d–%d", w.FunctionCode, w.StartAddress, w.StartAddress+w.Quantity-1)
}

// Serial returns the serial settings of the line.
func (l Line) Serial() modbus.SerialConfig {
	return modbus.SerialConfig{Port: l.SerialPort, Baud: l.BaudRate, DataBits: l.DataBits, StopBits: l.StopBits, Parity: l.Parity}
}

// NewID returns a random UUID.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
