package scalecodec_test

import (
	"bytes"
	"testing"

	scale "github.com/itering/scale.go"
	"github.com/itering/scale.go/runtime"
	"github.com/itering/scale.go/types"
	"github.com/itering/scale.go/utiles"
	"github.com/stretchr/testify/require"
)

func TestRuntimeVersions(t *testing.T) {
	t.Cleanup(types.Clean)
	_, err := runtime.Compile(utiles.HexToBytes(metadataV13))
	require.ErrorIs(t, err, runtime.ErrUnsupported)
	for name, raw := range map[string]string{"kusama": kusamaV14, "kusama9370": Kusama9370, "v15": v15, "v16": metadataV16} {
		t.Run(name, func(t *testing.T) {
			types.Clean()
			data := utiles.HexToBytes(raw)
			r, err := runtime.Compile(data)
			require.NoError(t, err)
			require.Empty(t, types.V14Types)
			_, err = runtime.Compile(data[:len(data)-1])
			require.Error(t, err)
			var m scale.MetadataDecoder
			m.Init(data)
			require.NoError(t, m.Process())
			for index, call := range m.Metadata.CallIndex {
				if call.Module.Name != "System" || call.Call.Name != "remark" {
					continue
				}
				// Unsigned V4 System.remark with one byte. Force a new prefix width on edit.
				rawTx := append([]byte{20, 4}, utiles.HexToBytes(index)...)
				rawTx = append(rawTx, 4, 'x')
				tx, err := r.DecodeExtrinsic(rawTx)
				require.NoError(t, err)
				require.Equal(t, "remark", tx.Call.Name)
				tx.Call.Fields[0].Bytes = bytes.Repeat([]byte{'a'}, 90)
				encoded, err := r.AppendExtrinsic(nil, tx)
				require.NoError(t, err)
				decoded, err := r.DecodeExtrinsic(encoded)
				require.NoError(t, err)
				require.Equal(t, tx.Call.Fields[0].Bytes, decoded.Call.Fields[0].Bytes)
				return
			}
			t.Fatal("missing System.remark")
		})
	}
}
