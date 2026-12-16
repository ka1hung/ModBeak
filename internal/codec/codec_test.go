package codec

import (
	"slices"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, c := range []struct {
		format string
		regs   []uint16
		text   string
	}{
		{U16, []uint16{0x1234}, "4660"},
		{U16, []uint16{0xFFFF}, "65535"},
		{I16, []uint16{0xFFFF}, "-1"},
		{I16, []uint16{0x8000}, "-32768"},
		{I16, []uint16{0x7FFF}, "32767"},
		{Hex, []uint16{0xCAFE}, "0xCAFE"},
		{Bin, []uint16{0x00FF}, "0000 0000 1111 1111"},
		{U32BE, []uint16{0xCAFE, 0xBEEF}, "3405692655"},
		{U32LE, []uint16{0xBEEF, 0xCAFE}, "3405692655"},
		{I32BE, []uint16{0xFFFF, 0xFFFF}, "-1"},
		{I32LE, []uint16{0x0000, 0x8000}, "-2147483648"},
		{F32BE, []uint16{0x4263, 0x1EB8}, "56.78000"},
		{F32LE, []uint16{0x1EB8, 0x4263}, "56.78000"},
		{F32BE, []uint16{0, 0}, "0.000000"},
		{F32BE, []uint16{0x7149, 0xF2CA}, "1.000000e+30"},
		{Bool, []uint16{1}, "TRUE"},
		{Bool, []uint16{0}, "FALSE"},
	} {
		if got := Decode(c.format, 0, c.regs); got != c.text {
			t.Errorf("%s %04X = %q, want %q", c.format, c.regs, got, c.text)
		}
		got, err := Encode(c.format, 0, c.text)
		if err != nil || !slices.Equal(got, c.regs) {
			t.Errorf("%s %q = %04X, %v, want %04X", c.format, c.text, got, err, c.regs)
		}
	}
}

func TestEncodeVariants(t *testing.T) {
	for _, c := range []struct {
		format, text string
		want         []uint16
	}{
		{Hex, "beef", []uint16{0xBEEF}}, {Hex, "0XBEEF", []uint16{0xBEEF}},
		{Bin, "1010", []uint16{10}}, {Bin, "1111_0000", []uint16{0xF0}},
		{Bool, "ON", []uint16{1}}, {Bool, "off", []uint16{0}}, {U16, " 7 ", []uint16{7}},
		{ASCII, "OK", []uint16{0x4F4B}}, {ASCII, "ABC", []uint16{0x4142, 0x4300}},
	} {
		got, err := Encode(c.format, 4, c.text)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s %q = %04X, %v", c.format, c.text, got, err)
		}
	}
}

func TestEncodeRejects(t *testing.T) {
	for _, c := range [][2]string{
		{U16, "-1"}, {U16, "65536"}, {U16, "abc"}, {U16, ""}, {U16, "1.5"}, {U16, "99999999999999999999"},
		{I16, "32768"}, {I16, "-32769"}, {Hex, "10000"}, {Hex, "xyz"}, {Bin, "2"}, {Bin, "11111111111111111"},
		{U32BE, "4294967296"}, {I32BE, "2147483648"}, {F32BE, "x"}, {F32BE, "1e39"},
		{Bool, "maybe"}, {ASCII, ""}, {ASCII, "ABCDE"}, {ASCII, "é"},
	} {
		if got, err := Encode(c[0], 4, c[1]); err == nil {
			t.Errorf("%s %q accepted as %04X", c[0], c[1], got)
		}
	}
}

func TestASCII(t *testing.T) {
	if got := Decode(ASCII, 3, []uint16{0x4869, 0x2100}); got != "Hi!" {
		t.Errorf("got %q", got)
	}
	if got := Decode(ASCII, 2, []uint16{0x0041}); got != ".A" {
		t.Errorf("got %q", got)
	}
	if Width(ASCII, 3) != 2 || Width(F32LE, 8) != 2 || Width(U16, 8) != 1 {
		t.Error("wrong width")
	}
}

func TestSanitize(t *testing.T) {
	if Sanitize(U16, true) != Bool || Sanitize(Bool, false) != U16 || Sanitize("junk", false) != U16 || Sanitize(F32LE, false) != F32LE {
		t.Error("wrong format")
	}
}
