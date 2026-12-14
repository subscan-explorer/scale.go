package scalecodec_test

import (
	"encoding/json"
	"math"
	"testing"

	scale "github.com/itering/scale.go"
	"github.com/itering/scale.go/types"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type mapMarshaler struct{}

func (mapMarshaler) MarshalJSON() ([]byte, error) { return []byte(`{"custom":42}`), nil }

func TestToMapJSONContract(t *testing.T) {
	var nilSlice []any
	var nilMap map[string]any
	nested := map[string]any{"n": uint64(math.MaxUint64), "nil": nilSlice, "empty": []any{},
		"call": []types.ExtrinsicParam{{Name: "x", Type: "Option", Value: nilMap}}}
	tx := &scale.GenericExtrinsic{
		VersionInfo: "84", ExtrinsicLength: 42, AddressType: "Id", Tip: decimal.New(123, -2),
		SignedExtensions: map[string]any{"e": decimal.New(21, -1)}, AccountId: "id", Signer: map[string]any{"Id": "id"},
		Signature: "sig", SignatureRaw: map[string]any{"Sr25519": "sig"}, Nonce: 7, Era: "00",
		ExtrinsicHash: "0x01", CallModuleFunction: "test", CallCode: "0102", CallModule: "Example",
		Params:    []scale.ExtrinsicParam{{Name: "p", Type: "T", TypeName: "TName", Value: []any{nested, true, int64(-1), uint16(12)}}},
		ParamsRaw: "0200", TransactionExtensionVersion: 1,
	}
	for _, g := range []*scale.GenericExtrinsic{
		nil, {}, tx, {Params: []scale.ExtrinsicParam{}, SignedExtensions: map[string]any{}},
		{AccountId: mapMarshaler{}}, {Signer: []byte{0, 1}}, {Signature: "\xff"}, {Signer: map[string]any{"\xff": "\xff"}},
		{SignatureRaw: math.Inf(1)},
	} {
		raw, err := json.Marshal(g)
		var want map[string]any
		if err == nil {
			require.NoError(t, json.Unmarshal(raw, &want))
		}
		require.Equal(t, want, g.ToMap())
	}
	mapped := tx.ToMap()["params"].([]any)[0].(map[string]any)["value"].([]any)[0].(map[string]any)
	mapped["n"] = 0
	require.Equal(t, uint64(math.MaxUint64), nested["n"])
	cycle := map[string]any{}
	cycle["self"] = cycle
	require.Nil(t, (&scale.GenericExtrinsic{Signer: cycle}).ToMap())
}
