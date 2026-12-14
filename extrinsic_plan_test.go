package scalecodec

import (
	"testing"

	"github.com/itering/scale.go/types"
	"github.com/stretchr/testify/require"
)

func TestGeneralExtensionsCacheTracksMetadata(t *testing.T) {
	m := &types.ExtrinsicMetadata{
		TransactionExtensionsByVersion: []types.TransactionExtensionsByVersion{{Version: 2, Extensions: []int{1, 0}}},
		TransactionExtensions: []types.TransactionExtensionMetadata{
			{Identifier: "A", TypeString: "U16"}, {Identifier: "B", TypeString: "U8"},
		},
	}
	check := func() {
		t.Helper()
		want, wantErr := m.ExtensionsForVersion(2)
		got, err := generalExtensions(m, 2)
		require.Equal(t, wantErr, err)
		require.Equal(t, want, got)
	}
	check()
	check()
	m.TransactionExtensions[1].TypeString = "U32"
	check()
	m.TransactionExtensionsByVersion[0].Extensions = []int{0, 1}
	check()
	m.TransactionExtensions[0].TypeString = ""
	check()
	m.TransactionExtensionsByVersion[0].Extensions = []int{8, 0}
	check()
	m.TransactionExtensionsByVersion = nil
	check()
}
