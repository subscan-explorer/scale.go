package types

import (
	"testing"

	"github.com/itering/scale.go/source"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/stretchr/testify/require"
)

func TestPrimitiveSequences(t *testing.T) {
	for _, tc := range []struct {
		name   string
		input  any
		raw    string
		output []any
	}{
		{"Vec<U16>", []uint16{0, 0x1234}, "0800003412", []any{uint16(0), uint16(0x1234)}},
		{"Vec<u32>", []uint32{1, 0xffffffff}, "0801000000ffffffff", []any{uint32(1), uint32(0xffffffff)}},
		{"[u64; 2]", []uint64{1, 1 << 63}, "01000000000000000000000000000080", []any{uint64(1), uint64(1 << 63)}},
		{"Vec<bOoL>", []bool{true, false}, "080100", []any{true, false}},
		{"Vec<u16>", []uint16(nil), "00", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.raw, Encode(tc.name, tc.input))
			var d ScaleDecoder
			d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("ff" + tc.raw + "ab"), Offset: 1}, nil)
			require.Equal(t, tc.output, d.ProcessAndUpdateData(tc.name))
			require.Equal(t, tc.raw, d.RawValue)
			require.Equal(t, 1+len(tc.raw)/2, d.Data.Offset)
			require.Equal(t, 0xab, d.ProcessAndUpdateData("u8"))
			require.Equal(t, tc.raw, Encode(tc.name, tc.output))
		})
	}
}

func TestSequenceElementCodec(t *testing.T) {
	type amounts []uint32
	RegCustomTypes(map[string]source.TypeStruct{
		"SequenceAmount":       {Type: "string", TypeString: "U32"},
		"SequenceAmount#42-42": {Type: "string", TypeString: "U16"},
	})
	for _, input := range []any{[]uint32{1, 2}, amounts{1, 2}, []any{uint32(1), uint32(2)}} {
		require.Equal(t, "080100000002000000", Encode("Vec<SequenceAmount>", input))
		require.Equal(t, "0801000200", EncodeWithOpt("Vec<SequenceAmount>", input, &ScaleDecoderOption{Spec: 42}))
	}
	require.Equal(t, "080100000002000000", Encode("Vec<u32>", []any{uint32(1), 2}))
	require.Equal(t, "deadbe", Encode("[u8; 3]", []byte{0xde, 0xad, 0xbe}))
	require.PanicsWithValue(t, "fixed length not match", func() { Encode("[u16; 2]", []uint16{1}) })
	require.PanicsWithValue(t, "fixed length not match", func() { Encode("U256", []byte{1}) })
}

func TestVecElementState(t *testing.T) {
	var v Vec
	opt := &ScaleDecoderOption{SubType: "u16"}
	v.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("0801000200ff")}, opt)
	v.Process()
	require.Equal(t, "0200", v.RawValue)
	require.Equal(t, 5, v.Data.Offset)

	v.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("08010002")}, opt)
	require.PanicsWithValue(t, "scale bytes underflow: need 2 bytes from offset 3, only 1 remaining", v.Process)
	require.Equal(t, "0100", v.RawValue)
	require.Equal(t, 3, v.Data.Offset)
}

func TestMetadataVecConversion(t *testing.T) {
	var d ScaleDecoder
	d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("00040461040462")}, nil)
	require.Nil(t, decodeMetadataVec[string](&d, "Vec<Text>"))
	require.Equal(t, []string{"a"}, decodeMetadataVec[string](&d, "Vec<Text>"))
	type label string
	require.Equal(t, []label{"b"}, decodeMetadataVec[label](&d, "Vec<Text>"))
}
