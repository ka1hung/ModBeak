package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// v1File is what ModBeak v1.2.0 writes, plus a device from before RTU existed.
const v1File = `{"version":1,"devices":[
{"id":"d1","name":"Legacy PLC","host":"192.168.1.10","port":502,"timeoutMs":1500,"retries":1,"serializeRequests":true,"autoReconnect":true,"minRequestGapMs":50},
{"id":"d2","name":"Bus","transport":"rtu","host":"","port":502,"serialPort":"COM3","baudRate":19200,"dataBits":8,"stopBits":2,"parity":"even","timeoutMs":3000,"retries":2,"pollIntervalMs":500,"serializeRequests":false,"autoReconnect":false,"minRequestGapMs":0}],
"watches":[
{"id":"w1","deviceId":"d1","unitId":1,"functionCode":3,"startAddress":1,"quantity":10,"format":"f32le","asciiCharsPerRow":8,"manualOnly":false},
{"id":"w2","deviceId":"gone","unitId":1,"functionCode":3,"startAddress":1,"quantity":10,"format":"u16"}],
"savedLayouts":[{"name":"a"}]}`

func TestParseV1(t *testing.T) {
	c, err := Parse([]byte(v1File))
	if err != nil {
		t.Fatal(err)
	}
	d := c.Devices[0]
	if d.Transport != "tcp" || d.BaudRate != 9600 || d.Parity != "none" || d.PollIntervalMs != 1000 || d.MinRequestGapMs != 50 || d.TimeoutMs != 1500 {
		t.Errorf("legacy device = %+v", d)
	}
	d = c.Devices[1]
	if d.SerialPort != "COM3" || d.BaudRate != 19200 || d.StopBits != 2 || d.Parity != "even" || d.AutoReconnect || !d.SerializeRequests {
		t.Errorf("rtu device = %+v", d)
	}
	if len(c.Watches) != 1 || c.Watches[0].Format != "f32le" {
		t.Errorf("watches = %+v", c.Watches)
	}
	if string(c.SavedLayouts) != `[{"name":"a"}]` {
		t.Errorf("layouts = %s", c.SavedLayouts)
	}
}

func TestRoundTrip(t *testing.T) {
	c, _ := Parse([]byte(v1File))
	c.Simulators = []Simulator{{Line: Line{ID: "s1", Name: "Sim", Transport: "tcp", Host: "127.0.0.1", Port: 1502, BaudRate: 9600, DataBits: 8, StopBits: 1, Parity: "none"},
		Data: []Cell{{UnitID: 1, FC: 3, Address: 2, Value: 7, Auto: "inc"}}}}
	a, _ := json.Marshal(c)
	c2, err := Parse(a)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(c2); !bytes.Equal(a, b) {
		t.Errorf("changed:\n%s\n%s", a, b)
	}
}

func TestParseRejects(t *testing.T) {
	for _, s := range []string{"", "{", "[]", "{}", `{"a":1}`} {
		if _, err := Parse([]byte(s)); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestNormalizeWatch(t *testing.T) {
	w := Watch{FunctionCode: 3, StartAddress: 65530, Quantity: 500, UnitID: 300, Format: "bool_"}
	w.Normalize()
	if w.Quantity != 7 || w.UnitID != 255 || w.Format != "u16" || w.ASCIICharsPerRow != 8 || w.ID == "" {
		t.Errorf("%+v", w)
	}
	w = Watch{FunctionCode: 1, Quantity: 9999, Format: "u16"}
	w.Normalize()
	if w.Quantity != 2000 || w.StartAddress != 1 || w.Format != "bool_" {
		t.Errorf("%+v", w)
	}
}

func open(t *testing.T, dir string) *File {
	t.Helper()
	f, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestImportV1LeavesItAlone(t *testing.T) {
	dir := t.TempDir()
	v1 := filepath.Join(dir, "config.json")
	if err := os.WriteFile(v1, []byte(v1File), 0o600); err != nil {
		t.Fatal(err)
	}
	f := open(t, dir)
	defer f.Close()
	c, notice, err := f.Load()
	if err != nil || len(c.Devices) != 2 || !strings.Contains(notice, "Imported 2 devices and 1 watches") {
		t.Fatalf("%+v %q %v", c, notice, err)
	}
	c.Devices = c.Devices[:1]
	if err := f.Save(c); err != nil {
		t.Fatal(err)
	}
	if c, notice, _ = f.Load(); len(c.Devices) != 1 || notice != "" {
		t.Errorf("imported again: %+v %q", c, notice)
	}
	if b, _ := os.ReadFile(v1); string(b) != v1File {
		t.Error("the v1 file changed")
	}
}

func TestInstances(t *testing.T) {
	dir := t.TempDir()
	a, b := open(t, dir), open(t, dir)
	if filepath.Base(a.Path) != "config.v2.json" || filepath.Base(b.Path) != "config.v2-2.json" || b.Instance != 2 {
		t.Errorf("%s %s", a.Path, b.Path)
	}
	a.Close()
	c := open(t, dir)
	if c.Instance != 1 {
		t.Errorf("instance %d, want 1", c.Instance)
	}
	b.Close()
	c.Close()
}

func TestDamagedFileIsKept(t *testing.T) {
	dir := t.TempDir()
	f := open(t, dir)
	defer f.Close()
	_ = os.WriteFile(f.Path, []byte("{broken"), 0o600)
	c, notice, err := f.Load()
	if err != nil || len(c.Devices) != 0 || notice == "" {
		t.Errorf("%+v %q %v", c, notice, err)
	}
	if m, _ := filepath.Glob(f.Path + "*.bad"); len(m) != 1 {
		t.Errorf("kept files: %v", m)
	}
}
