package types

import (
	"testing"

	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/stretchr/testify/assert"
)

func TestBytesAndHexBytes(t *testing.T) {
	raw := "1054657374"
	m := ScaleDecoder{}
	m.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(raw)}, nil)
	assert.Equal(t, "Test", m.ProcessAndUpdateData("Bytes").(string))
	assert.Equal(t, raw, Encode("Bytes", "Test"))

	hexRaw := "080102"
	m.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(hexRaw)}, nil)
	assert.Equal(t, "0x0102", m.ProcessAndUpdateData("HexBytes").(string))
	assert.Equal(t, hexRaw, Encode("HexBytes", "0x0102"))
}

func TestCompactU32Modes(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		value uint32
	}{
		{"fc", 63},
		{"0101", 64},
		{"fdff", 16383},
		{"02000100", 16384},
		{"feffffff", 1<<30 - 1},
		{"0300000040", 1 << 30},
		{"03ffffffff", 1<<32 - 1},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			input := utiles.HexToBytes("ff" + tc.raw + "ab")
			var c CompactU32
			c.Init(scaleBytes.ScaleBytes{Data: input, Offset: 1}, nil)
			c.Process()
			assert.Equal(t, int(tc.value), c.Value)
			assert.Equal(t, tc.raw, c.RawValue)
			assert.Equal(t, len(input)-2, c.CompactLength)
			assert.Equal(t, len(input)-1, c.Data.Offset)
			assert.Equal(t, tc.raw, Encode("Compact<u32>", tc.value))
			for i := 1; i < len(input)-1; i++ {
				c.Init(scaleBytes.ScaleBytes{Data: input[:i], Offset: 1}, nil)
				assert.Panics(t, c.Process)
			}
		})
	}
}

func TestOptionBool(t *testing.T) {
	m := ScaleDecoder{}
	m.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("01")}, &ScaleDecoderOption{SubType: "bool"})
	assert.Equal(t, true, m.ProcessAndUpdateData("Option<bool>").(bool))
	assert.Equal(t, "01", Encode("Option<bool>", true))
	assert.Equal(t, "02", Encode("Option<bool>", false))
	assert.Equal(t, "00", Encode("Option<bool>", nil))
}

func TestNull(t *testing.T) {
	m := ScaleDecoder{}
	m.Init(scaleBytes.ScaleBytes{Data: []byte{}}, nil)
	assert.Nil(t, m.ProcessAndUpdateData("Null"))
	assert.Equal(t, "", Encode("Null", nil))
}

func TestHashTypes(t *testing.T) {
	h256Raw := "1111111111111111111111111111111111111111111111111111111111111111"
	m := ScaleDecoder{}
	m.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(h256Raw)}, nil)
	assert.Equal(t, h256Raw, utiles.TrimHex(m.ProcessAndUpdateData("H256").(string)))
	assert.Equal(t, h256Raw, Encode("H256", "0x"+h256Raw))

	h512Raw := "2222222222222222222222222222222222222222222222222222222222222222" +
		"2222222222222222222222222222222222222222222222222222222222222222"
	m.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(h512Raw)}, nil)
	assert.Equal(t, h512Raw, utiles.TrimHex(m.ProcessAndUpdateData("H512").(string)))
	assert.Equal(t, h512Raw, Encode("H512", "0x"+h512Raw))
}
