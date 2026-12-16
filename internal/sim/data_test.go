package sim

import (
	"bytes"
	"testing"

	"github.com/ka1hung/modbeak/internal/modbus"
	"github.com/ka1hung/modbeak/internal/store"
)

func watches() []store.Watch {
	mk := func(id string, unit, fc, addr, qty int) store.Watch {
		return store.Watch{ID: id, DeviceID: "s", UnitID: unit, FunctionCode: fc, StartAddress: addr, Quantity: qty, Format: "u16"}
	}
	return []store.Watch{mk("h", 1, 3, 1, 10), mk("h2", 1, 3, 11, 5), mk("c", 1, 1, 1, 16), mk("d", 1, 2, 1, 8), mk("i", 2, 4, 1, 4)}
}

func TestHandle(t *testing.T) {
	d := NewData([]store.Cell{{UnitID: 1, FC: 3, Address: 10, Value: 0x1234}, {UnitID: 1, FC: 3, Address: 11, Value: 5},
		{UnitID: 1, FC: 2, Address: 1, Value: 1}, {UnitID: 2, FC: 4, Address: 4, Value: 9}})
	d.SetWatches(watches())
	for _, c := range []struct {
		name string
		unit byte
		req  []byte
		want []byte
	}{
		{"read across two windows", 1, []byte{3, 0, 9, 0, 2}, []byte{3, 4, 0x12, 0x34, 0, 5}},
		{"read past the end", 1, []byte{3, 0, 14, 0, 2}, []byte{0x83, 2}},
		{"read discrete", 1, []byte{2, 0, 0, 0, 8}, []byte{2, 1, 1}},
		{"read input", 2, []byte{4, 0, 3, 0, 1}, []byte{4, 2, 0, 9}},
		{"area without window", 2, []byte{3, 0, 0, 0, 1}, []byte{0x83, 2}},
		{"unknown unit", 9, []byte{3, 0, 0, 0, 1}, nil},
		{"unknown function", 1, []byte{7}, []byte{0x87, 1}},
		{"quantity 0", 1, []byte{3, 0, 0, 0, 0}, []byte{0x83, 3}},
		{"quantity 126", 1, []byte{3, 0, 0, 0, 126}, []byte{0x83, 3}},
		{"bad quantity beats bad address", 1, []byte{3, 0xFF, 0xFF, 0, 126}, []byte{0x83, 3}},
		{"end of address space", 1, []byte{3, 0xFF, 0xFF, 0, 2}, []byte{0x83, 2}},
		{"short", 1, []byte{3, 0, 0}, []byte{0x83, 3}},
		{"write one", 1, []byte{6, 0, 0, 0xAB, 0xCD}, []byte{6, 0, 0, 0xAB, 0xCD}},
		{"write many", 1, []byte{16, 0, 1, 0, 2, 4, 0, 1, 0, 2}, []byte{16, 0, 1, 0, 2}},
		{"write many, wrong byte count", 1, []byte{16, 0, 1, 0, 2, 3, 0, 1, 0, 2}, []byte{0x90, 3}},
		{"write many, half outside", 1, []byte{16, 0, 14, 0, 2, 4, 0, 7, 0, 7}, []byte{0x90, 2}},
		{"read back", 1, []byte{3, 0, 0, 0, 3}, []byte{3, 6, 0xAB, 0xCD, 0, 1, 0, 2}},
		{"nothing written by the failed one", 1, []byte{3, 0, 14, 0, 1}, []byte{3, 2, 0, 0}},
		{"coil on", 1, []byte{5, 0, 1, 0xFF, 0}, []byte{5, 0, 1, 0xFF, 0}},
		{"coil bad value", 1, []byte{5, 0, 1, 1, 0}, []byte{0x85, 3}},
		{"coils", 1, []byte{15, 0, 8, 0, 3, 1, 5}, []byte{15, 0, 8, 0, 3}},
		{"read coils", 1, []byte{1, 0, 0, 0, 16}, []byte{1, 2, 2, 5}},
	} {
		if got, _ := d.Handle(c.unit, c.req); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % X, want % X", c.name, got, c.want)
		}
	}
	if got := d.Counters("h2"); got != [3]int{5, 1, 11} {
		t.Errorf("counters %v", got)
	}
	d.ResetCounters("h2")
	if got := d.Counters("h2"); got != [3]int{} {
		t.Errorf("counters after reset %v", got)
	}
}

func TestAuto(t *testing.T) {
	d := NewData(nil)
	w := watches()[0]
	if d.Step() {
		t.Error("nothing is automatic yet")
	}
	d.Set(1, 3, 1, []uint16{65535}, Inc)
	d.Set(1, 3, 2, []uint16{5000}, Rnd)
	if !d.Step() {
		t.Error("not stepped")
	}
	v, auto := d.Values(w)
	if v[0] != 0 || v[1] > 999 || auto[1] != Inc || auto[2] != Rnd {
		t.Errorf("%v %v", v, auto)
	}
	if c := d.Cells(); len(c) != 2 || c[0].Auto != Inc {
		t.Errorf("stored %v", c)
	}
	d.Set(1, 3, 1, []uint16{3, 4}, "")
	if _, auto = d.Values(w); len(auto) != 0 {
		t.Errorf("still automatic: %v", auto)
	}
}

func FuzzHandle(f *testing.F) {
	f.Add(byte(1), []byte{16, 0, 1, 0, 2, 4, 0, 1, 0, 2})
	f.Add(byte(1), []byte{15, 0, 8, 0, 3, 1, 5})
	d := NewData(nil)
	d.SetWatches(watches())
	f.Fuzz(func(t *testing.T, unit byte, pdu []byte) {
		res, exc := d.Handle(unit, pdu)
		if exc != 0 && (len(res) != 2 || res[1] != byte(exc)) {
			t.Errorf("% X", res)
		}
		if exc == 0 && res != nil && modbus.Area(int(res[0])) == 0 {
			t.Errorf("% X", res)
		}
	})
}
