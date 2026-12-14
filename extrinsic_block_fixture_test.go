package scalecodec_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	scalecodec "github.com/itering/scale.go"
	"github.com/itering/scale.go/types"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/stretchr/testify/require"
)

// Set SUBSCAN_BLOCK_DECODE_FIXTURE_DIR to Subscan's libs/substrate/testdata/block_decode.
// Replay the original bytes independently of the decoded JSON snapshots.
func TestSubscanBlockExtrinsicRoundTrip(t *testing.T) {
	dir := os.Getenv("SUBSCAN_BLOCK_DECODE_FIXTURE_DIR")
	if dir == "" {
		t.Skip("Subscan block fixtures not configured")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	t.Cleanup(types.Clean)
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			types.Clean()
			data, err := os.ReadFile(file)
			require.NoError(t, err)
			var fixture struct {
				Spec         int      `json:"spec"`
				MetadataFile string   `json:"metadata_file"`
				MetadataRaw  string   `json:"metadata_raw"`
				Extrinsics   []string `json:"extrinsics_raw"`
			}
			require.NoError(t, json.Unmarshal(data, &fixture))
			require.NotEmpty(t, fixture.Extrinsics)
			if fixture.MetadataFile != "" {
				require.True(t, filepath.IsLocal(fixture.MetadataFile))
				raw, err := os.ReadFile(filepath.Join(dir, fixture.MetadataFile))
				require.NoError(t, err)
				fixture.MetadataRaw = strings.TrimSpace(string(raw))
			}
			metaBytes, err := hex.DecodeString(utiles.TrimHex(fixture.MetadataRaw))
			require.NoError(t, err)
			var m scalecodec.MetadataDecoder
			m.Init(metaBytes)
			m.Spec = fixture.Spec
			require.NoError(t, m.Process())
			for i, raw := range fixture.Extrinsics {
				input, err := hex.DecodeString(utiles.TrimHex(raw))
				require.NoError(t, err)
				opt := types.ScaleDecoderOption{Metadata: &m.Metadata, Spec: fixture.Spec}
				var d scalecodec.ExtrinsicDecoder
				d.Init(scaleBytes.ScaleBytes{Data: bytes.Clone(input)}, &opt)
				d.Process()
				require.Equal(t, len(input), d.Data.Offset, "extrinsic %d", i)
				tx := d.Value.(*scalecodec.GenericExtrinsic)
				encoded, err := tx.Encode(&opt)
				require.NoError(t, err)
				got, err := hex.DecodeString(encoded)
				require.NoError(t, err)
				require.True(t, bytes.Equal(input, got), "extrinsic %d %s.%s differs (original %d bytes, encoded %d)", i, tx.CallModule, tx.CallModuleFunction, len(input), len(got))
				t.Logf("extrinsic %d %s.%s matched %d bytes", i, tx.CallModule, tx.CallModuleFunction, len(input))
			}
		})
	}
}
