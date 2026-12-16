// Package codec converts between 16-bit registers and display text.
package codec

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Format names are the ones stored in v1 config files.
const (
	U16   = "u16"
	I16   = "i16"
	Hex   = "hex"
	Bin   = "bin"
	U32BE = "u32be"
	U32LE = "u32le"
	I32BE = "i32be"
	I32LE = "i32le"
	F32BE = "f32be"
	F32LE = "f32le"
	ASCII = "ascii"
	Bool  = "bool_"
)

var regsPer = map[string]int{U16: 1, I16: 1, Hex: 1, Bin: 1, U32BE: 2, U32LE: 2, I32BE: 2, I32LE: 2, F32BE: 2, F32LE: 2}

// Sanitize makes the format match the data: bits are always Bool, registers never.
func Sanitize(format string, bits bool) string {
	if bits {
		return Bool
	}
	if _, ok := regsPer[format]; ok || format == ASCII {
		return format
	}
	return U16
}

// Width is the number of registers (or bits) shown in one cell.
func Width(format string, asciiChars int) int {
	if format == ASCII {
		return (max(asciiChars, 1) + 1) / 2
	}
	return max(regsPer[format], 1)
}

// join32 puts two registers together; LE means the low word comes first (CDAB).
func join32(format string, r []uint16) uint32 {
	if strings.HasSuffix(format, "le") {
		return uint32(r[1])<<16 | uint32(r[0])
	}
	return uint32(r[0])<<16 | uint32(r[1])
}

func split32(format string, v uint32) []uint16 {
	if strings.HasSuffix(format, "le") {
		return []uint16{uint16(v), uint16(v >> 16)}
	}
	return []uint16{uint16(v >> 16), uint16(v)}
}

// Decode formats one cell. r must hold Width registers.
func Decode(format string, asciiChars int, r []uint16) string {
	switch format {
	case I16:
		return strconv.Itoa(int(int16(r[0])))
	case Hex:
		return fmt.Sprintf("0x%04X", r[0])
	case Bin:
		s := fmt.Sprintf("%016b", r[0])
		return s[:4] + " " + s[4:8] + " " + s[8:12] + " " + s[12:]
	case U32BE, U32LE:
		return strconv.FormatUint(uint64(join32(format, r)), 10)
	case I32BE, I32LE:
		return strconv.Itoa(int(int32(join32(format, r))))
	case F32BE, F32LE:
		return float7(float64(math.Float32frombits(join32(format, r))))
	case ASCII:
		b := make([]byte, 0, len(r)*2)
		for _, w := range r {
			b = append(b, byte(w>>8), byte(w))
		}
		b = b[:min(max(asciiChars, 1), len(b))]
		for i, c := range b {
			if c < 32 || c > 126 {
				b[i] = '.'
			}
		}
		return string(b)
	case Bool:
		if r[0] != 0 {
			return "TRUE"
		}
		return "FALSE"
	}
	return strconv.Itoa(int(r[0]))
}

// float7 shows 7 significant digits the way v1 did (Dart toStringAsPrecision).
func float7(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return strings.Replace(strconv.FormatFloat(v, 'g', -1, 64), "Inf", "Infinity", 1)
	}
	s := strconv.FormatFloat(v, 'e', 6, 64)
	i := strings.IndexByte(s, 'e')
	exp, _ := strconv.Atoi(s[i+1:])
	if exp < -6 || exp >= 7 {
		return fmt.Sprintf("%se%+d", s[:i], exp)
	}
	return strconv.FormatFloat(v, 'f', 6-exp, 64)
}

var errNumber = errors.New("Not a valid number") //nolint:staticcheck // shown to the user as is

func integer(s string, lo, hi int64) (int64, error) {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, errNumber
	}
	if err != nil || v < lo || v > hi {
		return 0, fmt.Errorf("Must be %d..%d", lo, hi)
	}
	return v, nil
}

// Encode parses user input into registers.
func Encode(format string, asciiChars int, s string) ([]uint16, error) {
	t := strings.TrimSpace(s)
	switch format {
	case U16:
		v, err := integer(t, 0, math.MaxUint16)
		return []uint16{uint16(v)}, err
	case I16:
		v, err := integer(t, math.MinInt16, math.MaxInt16)
		return []uint16{uint16(v)}, err
	case Hex:
		v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(t), "0x"), 16, 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return nil, errors.New("Not a valid hex number")
		}
		if err != nil || v > math.MaxUint16 {
			return nil, errors.New("Must be 0x0000..0xFFFF")
		}
		return []uint16{uint16(v)}, nil
	case Bin:
		v, err := strconv.ParseUint(strings.NewReplacer(" ", "", "_", "").Replace(t), 2, 16)
		if err != nil {
			return nil, errors.New("Must be 1..16 binary digits")
		}
		return []uint16{uint16(v)}, nil
	case U32BE, U32LE:
		v, err := integer(t, 0, math.MaxUint32)
		return split32(format, uint32(v)), err
	case I32BE, I32LE:
		v, err := integer(t, math.MinInt32, math.MaxInt32)
		return split32(format, uint32(v)), err
	case F32BE, F32LE:
		v, err := strconv.ParseFloat(t, 32)
		if errors.Is(err, strconv.ErrRange) {
			return nil, errors.New("Too large for Float32")
		}
		if err != nil {
			return nil, errNumber
		}
		return split32(format, math.Float32bits(float32(v))), nil
	case ASCII:
		if s == "" {
			return nil, errors.New("Enter at least one character")
		}
		if len([]rune(s)) > max(asciiChars, 1) {
			return nil, fmt.Errorf("Up to %d characters", max(asciiChars, 1))
		}
		b := []byte(s)
		for _, c := range b {
			if c > 127 {
				return nil, errors.New("ASCII characters only")
			}
		}
		if len(b)%2 == 1 {
			b = append(b, 0)
		}
		out := make([]uint16, len(b)/2)
		for i := range out {
			out[i] = uint16(b[i*2])<<8 | uint16(b[i*2+1])
		}
		return out, nil
	case Bool:
		switch strings.ToLower(t) {
		case "1", "true", "on":
			return []uint16{1}, nil
		case "0", "false", "off":
			return []uint16{0}, nil
		}
		return nil, errors.New("Expected TRUE, FALSE, 1 or 0")
	}
	return nil, fmt.Errorf("unknown format %q", format)
}
