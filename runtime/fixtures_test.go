package runtime_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itering/scale.go/runtime"
	"github.com/stretchr/testify/require"
)

type block struct {
	name     string
	spec     int
	metadata []byte
	txs      [][]byte
	events   []byte
}

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return raw
}

func unhex(t testing.TB, text string) []byte {
	t.Helper()
	data, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(text), "0x"))
	require.NoError(t, err)
	return data
}

func statemint(t testing.TB) block {
	b := block{name: "statemint", spec: 2005000, metadata: readFile(t, "../testdata/statemint_2005000_v16.scale")}
	var f struct{ General []struct{ Raw string } }
	require.NoError(t, json.Unmarshal(readFile(t, "../testdata/statemint_2005000_extrinsics.json"), &f))
	for _, v := range f.General {
		b.txs = append(b.txs, unhex(t, v.Raw))
	}
	require.Len(t, b.txs, 17)
	return b
}

func subscan(t testing.TB) []block {
	dir := os.Getenv("SUBSCAN_BLOCK_DECODE_FIXTURE_DIR")
	if dir == "" {
		t.Skip("Subscan block fixtures not configured")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	var blocks []block
	for _, path := range paths {
		var f struct {
			Name         string
			Spec         int
			MetadataFile string   `json:"metadata_file"`
			Raw          string   `json:"metadata_raw"`
			Extrinsics   []string `json:"extrinsics_raw"`
			Events       string   `json:"events_raw"`
		}
		require.NoError(t, json.Unmarshal(readFile(t, path), &f))
		if f.MetadataFile != "" {
			require.True(t, filepath.IsLocal(f.MetadataFile))
			f.Raw = string(readFile(t, filepath.Join(dir, f.MetadataFile)))
		}
		b := block{name: f.Name, spec: f.Spec, metadata: unhex(t, f.Raw), events: unhex(t, f.Events)}
		for _, raw := range f.Extrinsics {
			b.txs = append(b.txs, unhex(t, raw))
		}
		require.NotEmpty(t, b.txs)
		require.NotEmpty(t, b.events)
		blocks = append(blocks, b)
	}
	return blocks
}

func (b block) compile(t testing.TB) *runtime.Runtime {
	r, err := runtime.Compile(b.metadata)
	require.NoError(t, err)
	return r
}

func (b block) roundTrip(t *testing.T, r *runtime.Runtime) {
	for i, raw := range b.txs {
		tx, err := r.DecodeExtrinsic(raw)
		require.NoError(t, err, "extrinsic %d", i)
		got, err := r.AppendExtrinsic([]byte{123}, tx)
		require.NoError(t, err)
		require.True(t, got[0] == 123 && bytes.Equal(got[1:], raw), "extrinsic %d %s.%s", i, tx.Call.Module, tx.Call.Name)
	}
	if b.events != nil {
		events, err := r.DecodeEvents(b.events)
		require.NoError(t, err)
		got, err := r.AppendEvents(nil, events)
		require.NoError(t, err)
		require.True(t, bytes.Equal(got, b.events))
		t.Logf("%d extrinsics, %d events matched", len(b.txs), len(events))
	}
}

func TestStatemint(t *testing.T) {
	b := statemint(t)
	b.roundTrip(t, b.compile(t))
}

func TestAssetHubPaseo(t *testing.T) {
	var f struct{ Metadata, Extrinsic string }
	require.NoError(t, json.Unmarshal(readFile(t, "../testdata/assethub_paseo_10981619.json"), &f))
	b := block{spec: 2004000, metadata: unhex(t, f.Metadata), txs: [][]byte{unhex(t, f.Extrinsic)}}
	b.roundTrip(t, b.compile(t))
	b.compare(t)
}

func TestSubscan(t *testing.T) {
	for _, b := range subscan(t) {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			b.roundTrip(t, b.compile(t))
		})
	}
}
