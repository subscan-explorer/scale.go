package runtime_test

import (
	"reflect"
	"testing"

	scale "github.com/itering/scale.go"
	"github.com/itering/scale.go/types"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/stretchr/testify/require"
)

func (b block) compare(t *testing.T) {
	types.Clean()
	t.Cleanup(types.Clean)
	r := b.compile(t)
	var m scale.MetadataDecoder
	m.Init(b.metadata)
	m.Spec = b.spec
	require.NoError(t, m.Process())
	opt := types.ScaleDecoderOption{Metadata: &m.Metadata, Spec: b.spec}
	for i, raw := range b.txs {
		var d scale.ExtrinsicDecoder
		d.Init(scaleBytes.ScaleBytes{Data: raw}, &opt)
		d.Process()
		got, err := r.DecodeGenericExtrinsic(raw)
		require.NoError(t, err)
		if !reflect.DeepEqual(d.Value, got) {
			t.Errorf("extrinsic %d %s.%s differs from legacy decoder", i, got.CallModule, got.CallModuleFunction)
		}
	}
	if b.events == nil {
		return
	}
	var d scale.EventsDecoder
	d.Init(scaleBytes.ScaleBytes{Data: b.events}, &opt)
	d.Process()
	want := d.Value.([]any)
	events, err := r.DecodeEventMaps(b.events)
	require.NoError(t, err)
	require.Len(t, events, len(want))
	for i, v := range events {
		if !reflect.DeepEqual(want[i], v) {
			t.Fatalf("event %d differs from legacy decoder", i)
		}
	}
}

func TestStatemintCompatibility(t *testing.T) { statemint(t).compare(t) }

func TestSubscanCompatibility(t *testing.T) {
	for _, b := range subscan(t) {
		t.Run(b.name, b.compare)
	}
}
