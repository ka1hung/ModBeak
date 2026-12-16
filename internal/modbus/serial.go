package modbus

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// SerialConfig is a serial line setup. Parity is none, even or odd.
type SerialConfig struct {
	Port     string
	Baud     int
	DataBits int
	StopBits int
	Parity   string
}

// OpenSerial opens a port for RTU.
func OpenSerial(c SerialConfig) (serial.Port, error) {
	if c.Port == "" {
		return nil, fmt.Errorf("no serial port selected")
	}
	m := &serial.Mode{BaudRate: c.Baud, DataBits: c.DataBits,
		InitialStatusBits: &serial.ModemOutputBits{RTS: false, DTR: false}}
	if c.StopBits == 2 {
		m.StopBits = serial.TwoStopBits
	}
	switch c.Parity {
	case "even":
		m.Parity = serial.EvenParity
	case "odd":
		m.Parity = serial.OddParity
	}
	p, err := serial.Open(c.Port, m)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", c.Port, err)
	}
	return p, nil
}

// SilentTime is the 3.5 character gap that separates RTU frames. Above
// 19200 baud the specification fixes it at 1.75 ms.
func (c SerialConfig) SilentTime() time.Duration {
	if c.Baud <= 0 || c.Baud > 19200 {
		return 1750 * time.Microsecond
	}
	return time.Duration(3.5 * 11 * float64(time.Second) / float64(c.Baud))
}

// PortInfo describes a serial port.
type PortInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ListPorts returns the serial ports of this computer, in natural order.
func ListPorts() ([]PortInfo, error) {
	out := []PortInfo{}
	list, err := enumerator.GetDetailedPortsList()
	if err != nil {
		names, err2 := serial.GetPortsList()
		if err2 != nil {
			return out, err
		}
		for _, n := range names {
			out = append(out, PortInfo{Name: n})
		}
	}
	for _, p := range list {
		d := strings.TrimSpace(strings.TrimSuffix(p.Product, "("+p.Name+")"))
		if d == "" && p.IsUSB {
			d = "USB " + p.VID + ":" + p.PID
		}
		out = append(out, PortInfo{Name: p.Name, Description: d})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if len(a) != len(b) && strings.HasPrefix(a, "com") && strings.HasPrefix(b, "com") {
			return len(a) < len(b)
		}
		return a < b
	})
	return out, nil
}
