package runtime

import (
	"bytes"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompactBoundaries(t *testing.T) {
	p := &plan{kind: compact, size: 16}
	r := Runtime{types: map[int]*plan{0: p}}
	for _, n := range []uint64{0, 63, 64, 16383, 16384, 1<<30 - 1, 1 << 30, 1 << 32, 1 << 63, math.MaxUint64} {
		data, err := r.Append(nil, 0, Value{Number: n})
		require.NoError(t, err)
		v, err := r.Decode(0, data)
		require.NoError(t, err)
		require.Equal(t, n, v.Number)
		_, err = r.Decode(0, data[:len(data)-1])
		require.Error(t, err)
	}
	wide := append([]byte{51}, bytes.Repeat([]byte{0xff}, 16)...)
	v, err := r.Decode(0, wide)
	require.NoError(t, err)
	require.Equal(t, wide[1:], v.Bytes)
	out, err := r.Append(nil, 0, v)
	require.NoError(t, err)
	require.Equal(t, wide, out)
	for _, b := range [][]byte{{1, 0}, {2, 0, 0, 0}, {3, 1, 0, 0, 0}, {7, 0, 0, 0, 64, 0}, {55}, {0, 0}} {
		_, err := r.Decode(0, b)
		require.Error(t, err)
	}
}

func TestRecursiveVariantAndLimits(t *testing.T) {
	tree := &plan{id: 1, kind: enumeration}
	children := &plan{id: 2, kind: sequence, element: tree}
	tree.variants = map[byte]*variant{
		9:  {name: "Leaf"},
		20: {name: "Node", fields: []field{{name: "children", typ: children}}},
	}
	r := Runtime{types: map[int]*plan{1: tree, 2: children}}
	data := []byte{20, 8, 9, 20, 4, 9}
	v, err := r.Decode(1, data)
	require.NoError(t, err)
	require.Equal(t, "Node", v.Variant())
	require.Equal(t, "Leaf", v.Children[0].Children[0].Variant())
	require.Equal(t, 2, v.Children[0].TypeID())
	out, err := r.Append(nil, 1, v)
	require.NoError(t, err)
	require.Equal(t, data, out)
	for _, b := range [][]byte{{1}, {20, 4}, appendCompact([]byte{20}, maxValues+1), bytes.Repeat([]byte{20, 4}, maxDepth)} {
		_, err := r.Decode(1, b)
		require.Error(t, err)
	}
	v.Number = 99
	out, err = r.Append([]byte{1}, 1, v)
	require.Error(t, err)
	require.Equal(t, []byte{1}, out)
}

func TestValueEditsAndLengthPrefix(t *testing.T) {
	data := &plan{kind: sequence, plain: true}
	r := Runtime{calls: map[uint16]record{0x1234: {"Demo", &variant{name: "remark", fields: []field{{typ: data}}}}}}
	tx := &Extrinsic{Version: 4, Call: Record{Index: 0x1234, Fields: []Value{{Bytes: []byte{1}}}}}
	prefix := []byte{9, 8}
	for _, n := range []int{0, 80, 20000, 2} {
		tx.Call.Fields[0].Bytes = bytes.Repeat([]byte{42}, n)
		out, err := r.AppendExtrinsic(bytes.Clone(prefix), tx)
		require.NoError(t, err)
		require.Equal(t, prefix, out[:2])
		decoded, err := r.DecodeExtrinsic(out[2:])
		require.NoError(t, err)
		require.Equal(t, tx.Call.Fields[0].Bytes, decoded.Call.Fields[0].Bytes)
		tx = decoded
	}
	for _, bad := range [][]byte{nil, {4, 4}, {12, 4, 0x12, 0x34}, {12, 4, 0, 0}, {16, 4, 0x12, 0x34, 0, 1}, {16, 0x45, 1, 0, 0}} {
		_, err := r.DecodeExtrinsic(bad)
		require.Error(t, err)
	}
	for _, bad := range [][]byte{{4, 0, 0}, {4, 3, 0, 0, 0}, {0, 1}} {
		_, err := r.DecodeEvents(bad)
		require.Error(t, err)
	}
}

func TestBitCountAndIntegerOverflow(t *testing.T) {
	r := Runtime{types: map[int]*plan{1: {kind: bitSequence, size: 1}, 2: {kind: u16}, 3: {kind: option, variants: map[byte]*variant{0: {name: "None"}}}}}
	v, err := r.Decode(1, []byte{36, 0xaa, 0x01})
	require.NoError(t, err)
	require.Equal(t, uint64(9), v.Number)
	v.Bytes = []byte{0xff, 0}
	got, err := r.Append(nil, 1, v)
	require.NoError(t, err)
	require.Equal(t, []byte{36, 0xff, 0}, got)
	v.Number = 17
	_, err = r.Append(nil, 1, v)
	require.Error(t, err)
	_, err = r.Append(nil, 2, Value{Number: 65536})
	require.Error(t, err)
	_, err = r.Decode(3, []byte{2})
	require.Error(t, err)
}
