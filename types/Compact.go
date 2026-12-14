package types

import (
	"encoding/binary"
	"fmt"
	"math/big"
	"strings"

	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/shopspring/decimal"
)

type Compact struct {
	ScaleDecoder
	CompactLength int    `json:"compact_length"`
	CompactBytes  []byte `json:"compact_bytes"`
}

func (c *Compact) ProcessCompactBytes() {
	c.processCompactBytes(true)
}

func (c *Compact) processCompactBytes(keepRaw bool) {
	c.CompactLength = 1
	if c.Data.GetRemainingLength() > 0 {
		header := c.Data.Data[c.Data.Offset]
		if mode := header & 3; mode == 3 {
			c.CompactLength = 5 + int(header>>2)
		} else {
			c.CompactLength = 1 << mode
		}
	}
	c.CompactBytes = c.nextBytes(c.CompactLength, keepRaw)
	if c.CompactLength > 4 {
		// The big-integer mode uses a separate length byte.
		c.CompactBytes = c.CompactBytes[1:]
	}
}

func (c *Compact) Process() {
	c.ProcessCompactBytes()
	if c.CompactLength > 4 {
		c.requireCompleteCompactBytes()
	}
	if c.SubType == "" {
		c.Value = c.CompactBytes
		return
	}
	s := ScaleDecoder{TypeString: c.SubType, Data: scaleBytes.ScaleBytes{Data: c.compactBytesForSubType()}}
	byteData := s.decodeValue(c.SubType, false)
	var divValue uint64 = 1
	if c.CompactLength <= 4 {
		divValue = 4
	}
	switch v := byteData.(type) {
	case uint64:
		c.Value = v / divValue
	case uint16:
		c.Value = uint64(v) / divValue
	case uint32:
		c.Value = uint64(v) / divValue
	case int:
		c.Value = uint64(v) / divValue
	case decimal.Decimal:
		c.Value = v.Div(decimal.New(int64(divValue), 0)).Floor()
	case string:
		c.Value = decimal.RequireFromString(v).Div(decimal.New(int64(divValue), 0)).Floor()
	default:
		c.Value = byteData
	}
}

func (c *Compact) compactBytesForSubType() []byte {
	byteLength := 0
	switch strings.ToLower(c.SubType) {
	case "u16":
		byteLength = 2
	case "u32":
		byteLength = 4
	case "u64":
		byteLength = 8
	case "u128", "balance":
		byteLength = 16
	}
	if byteLength == 0 || len(c.CompactBytes) >= byteLength {
		return c.CompactBytes
	}
	compactBytes := make([]byte, byteLength)
	copy(compactBytes, c.CompactBytes)
	return compactBytes
}

func (c *Compact) compactValueLength() int {
	if c.CompactLength > 4 {
		return c.CompactLength - 1
	}
	return c.CompactLength
}

func (c *Compact) requireCompleteCompactBytes() {
	if expected := c.compactValueLength(); len(c.CompactBytes) != expected {
		panic(fmt.Sprintf("compact underflow: need %d bytes, got %d", expected, len(c.CompactBytes)))
	}
}

func (c *Compact) TypeStructString() string {
	return fmt.Sprintf("Compact<%s>", c.SubType)
}

func (c *Compact) Encode(value interface{}) string {
	var compactValue decimal.Decimal
	switch v := value.(type) {
	case uint64:
		compactValue = decimal.NewFromBigInt(new(big.Int).SetUint64(v), 0)
	case decimal.Decimal:
		compactValue = v
	case int64:
		compactValue = decimal.New(v, 0)
	case int:
		compactValue = decimal.New(int64(v), 0)
	case float64:
		compactValue = decimal.NewFromFloat(v)
	case string:
		compactValue = decimal.RequireFromString(v)
	}
	if compactValue.IsNegative() {
		return ""
	}
	var n *big.Int
	if compactValue.Exponent() == 0 {
		// In decimal v1.2 BigInt formats and reparses the integer.
		n = compactValue.Coefficient()
	} else {
		n = compactValue.BigInt()
	}
	if n.BitLen() <= 32 {
		return c.encodeUint32(uint32(n.Uint64()))
	}
	size := (n.BitLen() + 7) / 8
	if size > 67 { // six length bits, starting at four bytes
		return ""
	}
	c.Data.Data = make([]byte, 1+size)
	c.Data.Data[0] = byte(size-4)<<2 | 3
	n.FillBytes(c.Data.Data[1:])
	Reverse(c.Data.Data[1:])
	return utiles.BytesToHex(c.Data.Data)
}

func (c *Compact) encodeUint32(n uint32) string {
	switch {
	case n < 1<<6:
		c.Data.Data = []byte{byte(n << 2)}
	case n < 1<<14:
		c.Data.Data = binary.LittleEndian.AppendUint16(nil, uint16(n<<2)|1)
	case n < 1<<30:
		c.Data.Data = binary.LittleEndian.AppendUint32(nil, n<<2|2)
	default:
		c.Data.Data = make([]byte, 5)
		c.Data.Data[0] = 3
		binary.LittleEndian.PutUint32(c.Data.Data[1:], n)
	}
	return utiles.BytesToHex(c.Data.Data)
}

func Reverse(b []byte) {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
}

type CompactU32 struct {
	Compact
}

func (c *CompactU32) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	c.TypeString = "Compact<u32>"
	c.ScaleDecoder.Init(data, option)
}

func (c *CompactU32) Process() {
	c.process(true)
}

func (c *CompactU32) process(keepRaw bool) {
	c.processCompactBytes(keepRaw)
	c.requireCompleteCompactBytes()
	var b [8]byte
	copy(b[:], c.CompactBytes)
	value := int(binary.LittleEndian.Uint64(b[:]))
	if c.CompactLength <= 4 {
		value /= 4
	}
	c.Value = value
}

func (c *CompactU32) TypeStructString() string {
	return c.TypeString
}

func (c *CompactU32) Encode(value interface{}) string {
	var i uint64
	switch v := value.(type) {
	case int:
		if v < 0 {
			return ""
		}
		i = uint64(v)
	case decimal.Decimal:
		if v.IsNegative() {
			return ""
		}
		i = uint64(v.IntPart())
	case uint32:
		i = uint64(v)
	case uint64:
		i = v
	case int64:
		if v < 0 {
			return ""
		}
		i = uint64(v)
	case uint16:
		i = uint64(v)
	case float64:
		if v < 0 {
			return ""
		}
		i = uint64(v)
	}
	if i > 4294967295 {
		return ""
	}
	return c.encodeUint32(uint32(i))
}
