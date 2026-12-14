package runtime_test

import (
	"bytes"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSharedRuntime(t *testing.T) {
	b := statemint(t)
	r := b.compile(t)
	// Runtime must own its definitions and never touch the metadata buffer again.
	clear(b.metadata)
	id, ok := r.StorageType("System", "Number")
	require.True(t, ok)
	v, err := r.Decode(id, []byte{1, 0, 0, 0})
	require.NoError(t, err)
	require.Equal(t, uint64(1), v.Number)
	v.Number = 42
	out, err := r.Append(nil, id, v)
	require.NoError(t, err)
	require.Equal(t, []byte{42, 0, 0, 0}, out)
	_, ok = r.StorageType("System", "Unknown")
	require.False(t, ok)

	for range 4 {
		t.Run("reader", func(t *testing.T) {
			t.Parallel()
			b.roundTrip(t, r)
		})
	}
}

func TestGeneralExtensionsEdited(t *testing.T) {
	b := statemint(t)
	r := b.compile(t)
	raw := b.txs[0]
	tx, err := r.DecodeExtrinsic(raw)
	require.NoError(t, err)
	require.Equal(t, byte(1), tx.ExtensionVersion)
	for i, ext := range tx.Extensions {
		if ext.Name != "CheckNonce" {
			continue
		}
		tx.Extensions[i].Number = 1 << 20
		out, err := r.AppendExtrinsic(nil, tx)
		require.NoError(t, err)
		require.False(t, bytes.Equal(raw, out))
		g, err := r.DecodeGenericExtrinsic(out)
		require.NoError(t, err)
		require.Equal(t, 1<<20, g.Nonce)
		_, err = b.compile(t).AppendExtrinsic(nil, tx)
		require.Error(t, err, "do not mix typed values across runtime snapshots")
		return
	}
	t.Fatal("missing CheckNonce")
}
