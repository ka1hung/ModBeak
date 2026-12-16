// Package sim answers Modbus requests from editable values.
package sim

import (
	"math/rand/v2"
	"sort"
	"sync"

	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/store"
)

// Auto modes.
const (
	Inc = "inc" // +1 per second
	Rnd = "rnd" // random 0..999 per second
)

type key struct {
	unit, fc, addr int // addr is 1-based
}

// Data is the memory of one simulator. Only addresses inside a watch exist.
type Data struct {
	mu      sync.Mutex
	values  map[key]uint16
	auto    map[key]string
	watches []store.Watch
	count   map[string][2]int // watch id -> REQ, WRITE
	exc     int
}

// NewData loads stored values.
func NewData(cells []store.Cell) *Data {
	d := &Data{values: map[key]uint16{}, auto: map[key]string{}, count: map[string][2]int{}}
	for _, c := range cells {
		k := key{c.UnitID, c.FC, c.Address}
		d.values[k] = c.Value
		if c.Auto == Inc || c.Auto == Rnd {
			d.auto[k] = c.Auto
		}
	}
	return d
}

// SetWatches replaces the ranges that exist.
func (d *Data) SetWatches(w []store.Watch) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.watches = append([]store.Watch(nil), w...)
}

// Cells returns the values worth storing, sorted.
func (d *Data) Cells() []store.Cell {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []store.Cell{}
	for k, v := range d.values {
		if v != 0 || d.auto[k] != "" {
			out = append(out, store.Cell{UnitID: k.unit, FC: k.fc, Address: k.addr, Value: v, Auto: d.auto[k]})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.UnitID != b.UnitID {
			return a.UnitID < b.UnitID
		}
		if a.FC != b.FC {
			return a.FC < b.FC
		}
		return a.Address < b.Address
	})
	return out
}

// Values returns the raw values of a watch and its auto cells.
func (d *Data) Values(w store.Watch) ([]uint16, map[int]string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]uint16, w.Quantity)
	var auto map[int]string
	for i := range out {
		k := key{w.UnitID, w.FunctionCode, w.StartAddress + i}
		out[i] = d.values[k]
		if a := d.auto[k]; a != "" {
			if auto == nil {
				auto = map[int]string{}
			}
			auto[k.addr] = a
		}
	}
	return out, auto
}

// Set stores values from the user and their auto mode.
func (d *Data) Set(unit, fc, addr int, v []uint16, auto string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, x := range v {
		k := key{unit, fc, addr + i}
		d.values[k] = x
		delete(d.auto, k)
		if auto == Inc || auto == Rnd {
			d.auto[k] = auto
		}
	}
}

// Step advances the auto cells and reports whether there were any.
func (d *Data) Step() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, a := range d.auto {
		if a == Inc {
			d.values[k]++
		} else {
			d.values[k] = uint16(rand.IntN(1000)) //nolint:gosec // demo values
		}
	}
	return len(d.auto) > 0
}

// Counters returns REQ and WRITE of a watch and EXC of the whole simulator.
func (d *Data) Counters(watch string) [3]int {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.count[watch]
	return [3]int{c[0], c[1], d.exc}
}

// ResetCounters zeroes the counters of a watch and the exception counter.
func (d *Data) ResetCounters(watch string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.count, watch)
	d.exc = 0
}

// hasUnit reports whether any watch uses the unit id.
func (d *Data) hasUnit(unit int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.watches {
		if w.UnitID == unit {
			return true
		}
	}
	return false
}

// exists reports whether every address is inside some watch. addr is 1-based.
func (d *Data) exists(unit, fc, addr, qty int) bool {
next:
	for a := addr; a < addr+qty; a++ {
		for _, w := range d.watches {
			if w.UnitID == unit && w.FunctionCode == fc && w.Contains(a) {
				continue next
			}
		}
		return false
	}
	return true
}

// Handle runs a request and returns the response PDU; nil means no answer
// because the unit id does not exist. exc is the exception sent, if any.
func (d *Data) Handle(unit byte, pdu []byte) (res []byte, exc modbus.Exception) {
	if len(pdu) == 0 || !d.hasUnit(int(unit)) {
		return nil, 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	req, ok := modbus.ParseRequest(pdu)
	area := modbus.Area(int(pdu[0]))
	write := area != 0 && area != int(pdu[0])
	if area != 0 && ok {
		for _, w := range d.watches {
			if w.UnitID == int(unit) && w.FunctionCode == area && req.Addr+1 < w.StartAddress+w.Quantity && req.Addr+1+req.Qty > w.StartAddress {
				c := d.count[w.ID]
				c[0]++
				if write {
					c[1]++
				}
				d.count[w.ID] = c
			}
		}
	}
	fail := func(e modbus.Exception) ([]byte, modbus.Exception) {
		d.exc++
		return []byte{pdu[0] | 0x80, byte(e)}, e
	}
	if area == 0 {
		return fail(modbus.IllegalFunction)
	}
	if !ok {
		return fail(modbus.IllegalValue)
	}
	var v []uint16
	switch req.FC {
	case modbus.ReadCoils, modbus.ReadDiscrete, modbus.ReadHolding, modbus.ReadInput:
		limit := modbus.MaxReadRegs
		if modbus.IsBit(req.FC) {
			limit = modbus.MaxReadBits
		}
		if len(pdu) != 5 || req.Qty < 1 || req.Qty > limit {
			return fail(modbus.IllegalValue)
		}
	case modbus.WriteCoil:
		if len(pdu) != 5 || pdu[4] != 0 || (pdu[3] != 0 && pdu[3] != 0xFF) {
			return fail(modbus.IllegalValue)
		}
		v = []uint16{uint16(pdu[3] & 1)}
	case modbus.WriteRegister:
		if len(pdu) != 5 {
			return fail(modbus.IllegalValue)
		}
		v = modbus.UnpackRegs(pdu[3:5])
	case modbus.WriteCoils:
		if req.Qty < 1 || req.Qty > modbus.MaxWriteBits || len(pdu) != 6+(req.Qty+7)/8 || int(pdu[5]) != len(pdu)-6 {
			return fail(modbus.IllegalValue)
		}
		v = modbus.UnpackBits(pdu[6:], req.Qty)
	case modbus.WriteRegisters:
		if req.Qty < 1 || req.Qty > modbus.MaxWriteRegs || len(pdu) != 6+req.Qty*2 || int(pdu[5]) != req.Qty*2 {
			return fail(modbus.IllegalValue)
		}
		v = modbus.UnpackRegs(pdu[6:])
	}
	if !d.exists(int(unit), area, req.Addr+1, req.Qty) {
		return fail(modbus.IllegalAddress)
	}
	if write {
		for i, x := range v {
			d.values[key{int(unit), area, req.Addr + 1 + i}] = x
		}
		return append([]byte(nil), pdu[:5]...), 0 // echo of address and value / quantity
	}
	v = make([]uint16, req.Qty)
	for i := range v {
		v[i] = d.values[key{int(unit), area, req.Addr + 1 + i}]
	}
	body := modbus.PackRegs(v)
	if modbus.IsBit(area) {
		body = modbus.PackBits(v)
	}
	return append([]byte{pdu[0], byte(len(body))}, body...), 0
}
