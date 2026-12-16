// Package live holds what the scanner and the simulator report while running:
// connection states, window contents, the packet log and the error log.
package live

import (
	"fmt"
	"sync"
	"time"

	"github.com/ka1hung/modbeak/internal/codec"
	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/store"
)

// Log limits, same as v1.
const (
	MaxPackets = 2000
	MaxErrors  = 500
)

// Connection states of a device or simulator.
const (
	Offline    = "offline"
	Connecting = "connecting"
	Online     = "online"
	Failed     = "error"
)

// Conn is the state shown in the sidebar and header.
type Conn struct {
	State   string `json:"state"`
	Error   string `json:"error"`
	Clients int    `json:"clients"` // simulators only
}

// View is the content of one window.
type View struct {
	// Cells are formatted values; nil until there is data.
	Cells []string `json:"cells"`
	Error string   `json:"error"` // last read failed
	// Counters are OK, ERR, AVG ms (scan) or REQ, WRITE, EXC (simulator).
	Counters [3]int `json:"counters"`
	// Auto lists cells the simulator changes by itself, by address.
	Auto map[int]string `json:"auto,omitempty"`
}

// Cells formats raw values for a watch.
func Cells(w store.Watch, raw []uint16) []string {
	width := codec.Width(w.Format, w.ASCIICharsPerRow)
	out := make([]string, 0, len(raw)/width)
	for i := 0; i+width <= len(raw); i += width {
		out = append(out, codec.Decode(w.Format, w.ASCIICharsPerRow, raw[i:i+width]))
	}
	return out
}

// Error is one entry of the error log.
type Error struct {
	DeviceID string `json:"deviceId"`
	Time     string `json:"time"`
	Source   string `json:"source"` // CONN, POLL or EXC
	Watch    string `json:"watch"`
	Message  string `json:"message"`
}

// Row is one line of the COMM view.
type Row struct {
	Seq       uint64 `json:"seq"`
	Time      string `json:"time"`
	TX        bool   `json:"tx"`
	Summary   string `json:"summary"`
	Exception bool   `json:"exception"`
	Hex       string `json:"hex"`
}

type packet struct {
	modbus.Packet
	seq    uint64
	device string
}

// Log keeps the latest packets and errors of all devices.
type Log struct {
	mu      sync.Mutex
	seq     uint64
	packets []packet
	errs    []Error
}

func clock(t time.Time) string { return t.Format("15:04:05.000") }

// Packet records a frame.
func (l *Log) Packet(device string, p modbus.Packet) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	// Let the slice grow to twice the limit so old entries are dropped in bulk.
	if len(l.packets) >= 2*MaxPackets {
		l.packets = append(l.packets[:0], l.packets[len(l.packets)-MaxPackets+1:]...)
	}
	l.packets = append(l.packets, packet{p, l.seq, device})
}

// Seq is the number of the newest packet.
func (l *Log) Seq() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seq
}

// Error records an error and returns the entry.
func (l *Log) Error(device, source, watch, message string) Error {
	e := Error{device, clock(time.Now()), source, watch, message}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.errs) >= MaxErrors {
		l.errs = append(l.errs[:0], l.errs[len(l.errs)-MaxErrors+1:]...)
	}
	l.errs = append(l.errs, e)
	return e
}

// Errors returns a copy of the error log, oldest first.
func (l *Log) Errors() []Error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Error{}, l.errs...)
}

// ClearErrors drops the errors of one device.
func (l *Log) ClearErrors(device string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	keep := l.errs[:0]
	for _, e := range l.errs {
		if e.DeviceID != device {
			keep = append(keep, e)
		}
	}
	l.errs = keep
}

// Comm returns the frames that belong to a watch and are newer than after:
// its polls, writes into its range and their responses. first is the oldest
// packet still kept; the caller drops older rows.
func (l *Log) Comm(w store.Watch, sim bool, after uint64) (rows []Row, first uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rows = []Row{}
	all := l.packets[max(0, len(l.packets)-MaxPackets):]
	if len(all) == 0 {
		return rows, l.seq + 1
	}
	open := map[uint64]bool{}
	for _, p := range all {
		if p.device != w.DeviceID {
			continue
		}
		if request := p.TX != sim; request {
			if !matches(p.Packet, w, sim) {
				continue
			}
			open[p.Pair] = true
		} else {
			if !open[p.Pair] {
				continue
			}
			delete(open, p.Pair)
		}
		if p.seq > after {
			rows = append(rows, row(p))
		}
	}
	return rows, all[0].seq
}

func matches(p modbus.Packet, w store.Watch, sim bool) bool {
	unit, pdu, ok := p.PDU()
	if !ok || int(unit) != w.UnitID {
		return false
	}
	r, ok := modbus.ParseRequest(pdu)
	if !ok || modbus.Area(r.FC) != w.FunctionCode {
		return false
	}
	start := w.StartAddress - 1
	// The scanner's own polls match exactly, so that two overlapping watches
	// do not show each other's reads. A simulator's clients read as they like.
	if r.FC == w.FunctionCode && !sim {
		return r.Addr == start && r.Qty == w.Quantity
	}
	return r.Addr < start+w.Quantity && r.Addr+r.Qty > start
}

func row(p packet) Row {
	r := Row{Seq: p.seq, Time: clock(p.Time), TX: p.TX, Hex: fmt.Sprintf("% X", p.Data)}
	unit, fc := byte(0), byte(0)
	name := "unit"
	if p.RTU {
		name = "slv"
		if len(p.Data) < 2 {
			return r
		}
		unit, fc = p.Data[0], p.Data[1]
	} else {
		unit, fc = p.Data[6], p.Data[7]
	}
	r.Summary = fmt.Sprintf("%s=%02X FC=%02X", name, unit, fc&0x7F)
	if r.Exception = fc&0x80 != 0; r.Exception {
		r.Summary += "*"
	}
	return r
}
