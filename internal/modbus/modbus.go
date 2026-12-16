// Package modbus holds the wire protocol shared by the scanner and the
// simulator: CRC, MBAP and RTU framing, requests, exceptions and clients.
// Addresses in this package are wire addresses (0-based).
package modbus

import (
	"errors"
	"fmt"
	"time"
)

// Function codes.
const (
	ReadCoils      = 1
	ReadDiscrete   = 2
	ReadHolding    = 3
	ReadInput      = 4
	WriteCoil      = 5
	WriteRegister  = 6
	WriteCoils     = 15
	WriteRegisters = 16
)

// Quantity limits from the Modbus specification.
const (
	MaxReadBits  = 2000
	MaxReadRegs  = 125
	MaxWriteBits = 1968
	MaxWriteRegs = 123
)

// Exception codes used by the simulator.
const (
	IllegalFunction = 1
	IllegalAddress  = 2
	IllegalValue    = 3
)

// IsBit reports whether fc reads single bits (coils / discrete inputs).
func IsBit(fc int) bool { return fc == ReadCoils || fc == ReadDiscrete }

// Exception is an exception response from a slave.
type Exception byte

var exceptionText = map[Exception]string{
	1: "illegal function", 2: "illegal data address", 3: "illegal data value",
	4: "slave device failure", 5: "acknowledge", 6: "slave device busy",
	7: "negative acknowledge", 8: "memory parity error",
	10: "gateway path unavailable", 11: "gateway target device failed to respond",
}

func (e Exception) Error() string {
	t, ok := exceptionText[e]
	if !ok {
		t = "unknown code"
	}
	return fmt.Sprintf("Modbus exception %02X: %s", byte(e), t)
}

// ErrDisconnected means the transport is closed or dropped.
var ErrDisconnected = errors.New("disconnected")

// TimeoutError means the slave did not answer in time.
type TimeoutError time.Duration

func (e TimeoutError) Error() string {
	return fmt.Sprintf("timeout: no response in %d ms", time.Duration(e).Milliseconds())
}

// Packet is one frame on the wire, as shown in the COMM view.
type Packet struct {
	Time time.Time
	TX   bool
	RTU  bool
	// Pair ties a response to its request. 0 = no known request.
	Pair uint64
	Data []byte
}

// PDU returns the unit id and PDU of the frame; ok is false if it is too short.
func (p Packet) PDU() (unit byte, pdu []byte, ok bool) {
	if p.RTU {
		if len(p.Data) < 4 {
			return 0, nil, false
		}
		return p.Data[0], p.Data[1 : len(p.Data)-2], true
	}
	if len(p.Data) < 8 {
		return 0, nil, false
	}
	return p.Data[6], p.Data[7:], true
}

// Request is the addressing part of a request PDU.
type Request struct {
	FC, Addr, Qty int
}

// ParseRequest reads function code, address and quantity. Unknown function
// codes return ok with Addr and Qty zero.
func ParseRequest(pdu []byte) (r Request, ok bool) {
	if len(pdu) == 0 {
		return r, false
	}
	r.FC = int(pdu[0])
	switch r.FC {
	case ReadCoils, ReadDiscrete, ReadHolding, ReadInput, WriteCoils, WriteRegisters, WriteCoil, WriteRegister:
		if len(pdu) < 5 {
			return r, false
		}
		r.Addr, r.Qty = u16(pdu[1:]), 1
		if r.FC != WriteCoil && r.FC != WriteRegister {
			r.Qty = u16(pdu[3:])
		}
	}
	return r, true
}

// Area maps a function code to the read function code of the same data area:
// coils for 1/5/15, holding registers for 3/6/16. 0 = unsupported.
func Area(fc int) int {
	switch fc {
	case WriteCoil, WriteCoils:
		return ReadCoils
	case WriteRegister, WriteRegisters:
		return ReadHolding
	case ReadCoils, ReadDiscrete, ReadHolding, ReadInput:
		return fc
	}
	return 0
}

func u16(b []byte) int             { return int(b[0])<<8 | int(b[1]) }
func put16(b []byte, v int) []byte { return append(b, byte(v>>8), byte(v)) }

// PackBits packs bits LSB first, as used by FC 01, 02 and 15.
func PackBits(v []uint16) []byte {
	out := make([]byte, (len(v)+7)/8)
	for i, b := range v {
		if b != 0 {
			out[i/8] |= 1 << (i % 8)
		}
	}
	return out
}

// UnpackBits is the reverse of PackBits for n bits.
func UnpackBits(b []byte, n int) []uint16 {
	out := make([]uint16, n)
	for i := range out {
		out[i] = uint16(b[i/8]>>(i%8)) & 1
	}
	return out
}

// PackRegs writes registers big-endian.
func PackRegs(v []uint16) []byte {
	out := make([]byte, 0, len(v)*2)
	for _, r := range v {
		out = put16(out, int(r))
	}
	return out
}

// UnpackRegs is the reverse of PackRegs.
func UnpackRegs(b []byte) []uint16 {
	out := make([]uint16, len(b)/2)
	for i := range out {
		out[i] = uint16(u16(b[i*2:]))
	}
	return out
}

// MBAP wraps a PDU in a Modbus TCP frame.
func MBAP(tid uint16, unit byte, pdu []byte) []byte {
	n := len(pdu) + 1
	out := []byte{byte(tid >> 8), byte(tid), 0, 0, byte(n >> 8), byte(n), unit}
	return append(out, pdu...)
}

// MaxMBAPLength is the largest valid MBAP length field (unit id + PDU).
const MaxMBAPLength = 254

// RTUFrame wraps a PDU in an RTU frame with its CRC.
func RTUFrame(unit byte, pdu []byte) []byte {
	return AppendCRC(append([]byte{unit}, pdu...))
}

var crcTable = func() (t [256]uint16) {
	for i := range t {
		c := uint16(i)
		for range 8 {
			if c&1 != 0 {
				c = c>>1 ^ 0xA001
			} else {
				c >>= 1
			}
		}
		t[i] = c
	}
	return
}()

// CRC computes the Modbus CRC-16.
func CRC(b []byte) uint16 {
	c := uint16(0xFFFF)
	for _, x := range b {
		c = c>>8 ^ crcTable[byte(c)^x]
	}
	return c
}

// AppendCRC appends the CRC, low byte first.
func AppendCRC(b []byte) []byte {
	c := CRC(b)
	return append(b, byte(c), byte(c>>8))
}

// CheckCRC verifies the trailing CRC of an RTU frame.
func CheckCRC(b []byte) bool {
	if len(b) < 3 {
		return false
	}
	n := len(b) - 2
	return CRC(b[:n]) == uint16(b[n])|uint16(b[n+1])<<8
}

// RTUResponseLen is the length on the wire of a normal RTU response.
// Exception responses are always 5 bytes.
func RTUResponseLen(fc, qty int) int {
	switch fc {
	case ReadCoils, ReadDiscrete:
		return 5 + (qty+7)/8
	case ReadHolding, ReadInput:
		return 5 + qty*2
	}
	return 8
}
