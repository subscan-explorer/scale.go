package scalecodec

import (
	"strings"
	"testing"

	"github.com/itering/scale.go/source"
	"github.com/itering/scale.go/types"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestSignedExtraAssetPaymentOrder(t *testing.T) {
	types.RegCustomTypes(map[string]source.TypeStruct{
		"TestAssetPayment": {Type: "struct", TypeMapping: [][]string{{"tip", "Compact<U32>"}, {"asset_id", "Option<U16>"}}},
	})
	metadata := &types.MetadataStruct{MetadataVersion: 14, Extrinsic: &types.ExtrinsicMetadata{
		SignedExtensions: []types.SignedExtensions{
			{Identifier: "Before", TypeString: "Option<U8>"},
			{Identifier: "CheckMortality", TypeString: "EraExtrinsic"},
			{Identifier: "ChargeAssetTxPayment", TypeString: "TestAssetPayment"},
			{Identifier: "CheckNonce", TypeString: "Compact<U32>"},
			{Identifier: "After", TypeString: "Bool"},
		},
	}}
	opt := &types.ScaleDecoderOption{Metadata: metadata}
	const raw = "0055021c0134120c01"
	var d ExtrinsicDecoder
	d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(raw)}, opt)
	var tx GenericExtrinsic
	require.True(t, d.decodeExtrinsicExtra(&tx))
	tx.Era, tx.Nonce = d.Era, d.Nonce
	require.Equal(t, "7", tx.Tip.String())
	require.Equal(t, raw, tx.encodeExtrinsicExtra(opt))

	payment := tx.SignedExtensions["ChargeAssetTxPayment"].(map[string]any)
	payment["asset_id"] = uint16(1)
	require.Equal(t, "0055021c0101000c01", tx.encodeExtrinsicExtra(opt))
	delete(tx.SignedExtensions, "ChargeAssetTxPayment")
	tx.Tip = decimal.NewFromInt(5)
	require.Equal(t, "00550214000c01", tx.encodeExtrinsicExtra(opt))
}

func TestExtrinsicBitVecLengthsAndEdits(t *testing.T) {
	types.RegCustomTypes(map[string]source.TypeStruct{
		"TestBitfield": {Type: "struct", TypeMapping: [][]string{{"bits", "BitVec"}, {"tag", "U8"}}},
	})
	meta := &types.MetadataStruct{CallIndex: map[string]types.CallIndex{
		"0102": {Call: types.MetadataCalls{Args: []types.MetadataModuleCallArgument{
			{Type: "U8"}, {Type: "Vec<TestBitfield>"}, {Type: "Option<BitVec>"},
		}}},
	}}
	opt := &types.ScaleDecoderOption{Metadata: meta}
	// Two identical 15-byte payloads have 119 and 120 bits. The tail has 13.
	payload := strings.Repeat("00", 15)
	params := "0908dd01" + payload + "aae101" + payload + "bb0134de00"
	body := "050102" + params
	raw := types.Encode("Compact<U32>", len(body)/2) + body
	var d ExtrinsicDecoder
	d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(raw)}, opt)
	d.Process()
	tx := d.Value.(*GenericExtrinsic)
	require.Equal(t, params, tx.ParamsRaw)
	encoded, err := tx.Encode(opt)
	require.NoError(t, err)
	require.Equal(t, raw, encoded)

	items := tx.Params[1].Value.([]any)
	items[0].(map[string]any)["tag"] = 0xcc
	tx.Params[2].Value = "0b00000001_11111111"
	encoded, err = tx.Encode(opt)
	require.NoError(t, err)
	want := strings.Replace(raw, "aae101", "cce101", 1)
	require.Equal(t, strings.TrimSuffix(want, "34de00")+"4001ff", encoded)
	require.Equal(t, params, tx.ParamsRaw)
}
