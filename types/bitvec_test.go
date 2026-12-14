package types

import (
	"strings"
	"testing"

	"github.com/itering/scale.go/source"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/stretchr/testify/require"
)

func TestBitVecBitCount(t *testing.T) {
	for _, tc := range []struct{ text, raw string }{
		{"0b", "00"},
		{"0b1", "0401"},
		{"0b00010111", "2017"},
		{"0b00000001_1", "240101"},
		{"0b11011110_00000", "34de00"},
		{"0b11011110_00000000", "40de00"},
		{"0b" + strings.Repeat("00000000_", 7) + "0000000", "fc" + strings.Repeat("00", 8)},
		{"0b" + strings.Repeat("00000000_", 7) + "00000000", "0101" + strings.Repeat("00", 8)},
	} {
		require.Equal(t, tc.raw, Encode("BitVec", tc.text))
	}
}

func TestBitVecRetainsPartialByte(t *testing.T) {
	// Each pair has the same padded display string but different bit counts.
	for _, raw := range []string{"34de00", "40de00", "2401ff", "4001ff", "dd01" + strings.Repeat("00", 15), "e101" + strings.Repeat("00", 15)} {
		var b BitVec
		b.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("ff" + raw + "aa"), Offset: 1}, nil)
		b.Process()
		require.Equal(t, raw, b.RawValue)
		require.Equal(t, 1, b.Data.GetRemainingLength())
		require.Equal(t, raw, b.Encode(b.Value))
	}

	var b BitVec
	b.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("34de00")}, nil)
	b.Process()
	require.Equal(t, "0b11011110_00000000", b.Value)
	require.Equal(t, "40de00", Encode("BitVec", b.Value), "a bare padded string specifies two complete bytes")
	require.Equal(t, "40deff", b.Encode("0b11011110_11111111"), "edits must not inherit a stale bit count")
	require.Equal(t, "24de00", b.Encode("0b11011110_0"), "an explicit partial group takes priority")
}

func TestBitVecInvalidLengthHint(t *testing.T) {
	for _, original := range []string{"", "fc", "34de", "34ffff", "04de00", "44de00", "07de00000000", "zzzzzz", "01"} {
		require.Equal(t, "40de00", encodeBitVec("0b11011110_00000000", original))
	}
}

func TestNestedBitVecPositions(t *testing.T) {
	RegCustomTypes(map[string]source.TypeStruct{
		"TestBitVariants": {Type: "enum", TypeMapping: [][]string{
			{"Bits", "BitVec"}, {"Inline", `[["tag","U8"],["bits","BitVec"]]`},
		}},
	})
	meta := &MetadataStruct{CallIndex: map[string]CallIndex{
		"1234": {Call: MetadataCalls{Args: []MetadataModuleCallArgument{{Type: "BitVec"}}}},
	}}
	for _, tc := range []struct{ typ, raw string }{
		{"TestBitVariants", "0034de00"}, {"TestBitVariants", "01ab34de00"},
		{"Call", "123434de00"}, {"OpaqueCall", "14123434de00"},
		{"WrapperOpaque<BitVec>", "0c34de00"}, {"Result<BitVec,U8>", "0034de00"},
		{"[BitVec; 2]", "34de0040de00"}, {"BoundedVec<BitVec, 2>", "0834de0040de00"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			opt := &ScaleDecoderOption{Metadata: meta}
			var d ScaleDecoder
			d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(tc.raw)}, opt)
			value := d.ProcessAndUpdateData(tc.typ)
			require.Equal(t, tc.raw, originalHex(d.RawValue).encode(tc.typ, value, opt))
		})
	}
}
