package types

import (
	"strings"
	"sync"
	"testing"

	"github.com/itering/scale.go/source"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/stretchr/testify/require"
)

func TestNestedCodecPlan(t *testing.T) {
	RegCustomTypes(map[string]source.TypeStruct{
		"PlanAmount":       {Type: "string", TypeString: "U32"},
		"PlanAmount#42-42": {Type: "string", TypeString: "U16"},
		"PlanItem": {Type: "enum", TypeMapping: [][]string{
			{"Skip", "NULL"}, {"Batch", `[["amount","PlanAmount"],["calls","Vec<Call>"]]`},
		}},
		"PlanEnvelope": {Type: "struct", TypeMapping: [][]string{
			{"tag", "U8"}, {"item", "Option<PlanItem>"}, {"flag", "bool"},
		}},
	})
	for _, spec := range []int{42, 43, 42, 43} {
		amount := "34120000"
		var want any = uint32(0x1234)
		if spec == 42 {
			amount, want = "3412", uint16(0x1234)
		}
		opt := &ScaleDecoderOption{Spec: spec, Metadata: opaqueTestMetadata()}
		raw := "090101" + amount + "0400007856341201"
		var d ScaleDecoder
		d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("ff" + raw + "ab"), Offset: 1}, opt)
		value := d.ProcessAndUpdateData("PlanEnvelope").(map[string]any)
		batch := value["item"].(map[string]any)["Batch"].(map[string]any)
		require.Equal(t, want, batch["amount"])
		require.Equal(t, []string{"000078563412"}, d.InternalCall)
		require.Equal(t, raw, d.RawValue)
		require.Equal(t, 0xab, d.ProcessAndUpdateData("U8"))
		require.Equal(t, raw, EncodeWithOpt("PlanEnvelope", value, opt))

		// A failure following a successful Call must not leak its state.
		var truncated ScaleDecoder
		truncated.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes("ef" + raw[:len(raw)-2])}, opt)
		require.Equal(t, 0xef, truncated.ProcessAndUpdateData("U8"))
		require.Panics(t, func() { truncated.ProcessAndUpdateData("PlanEnvelope") })
		require.Equal(t, 1, truncated.Data.Offset)
		require.Equal(t, "ef", truncated.RawValue)
		require.Empty(t, truncated.InternalCall)
	}
}

func TestPlanRegistrationAndRecursion(t *testing.T) {
	register := func(fieldType string) {
		RegCustomTypes(map[string]source.TypeStruct{
			"PlanNode": {Type: "struct", TypeMapping: [][]string{{"n", fieldType}, {"child", "Option<PlanNode>"}}},
		})
	}
	for _, tc := range []struct{ typ, raw string }{
		{"U8", "01010200"}, {"U16", "010001020000"},
	} {
		register(tc.typ)
		var d ScaleDecoder
		d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(tc.raw)}, nil)
		require.Equal(t, tc.raw, Encode("PlanNode", d.ProcessAndUpdateData("PlanNode")))
		require.Equal(t, tc.raw, d.RawValue)
	}
}

func TestPlanEnumDiscriminants(t *testing.T) {
	RegCustomTypes(map[string]source.TypeStruct{
		"PlanCode": {Type: "enum", TypeMapping: [][]string{{"First", "7"}, {"Last", "7"}, {"Other", "42"}}},
	})
	var d ScaleDecoder
	d.Init(scaleBytes.ScaleBytes{Data: []byte{7, 42, 1}}, nil)
	require.Equal(t, "Last", d.ProcessAndUpdateData("PlanCode"))
	require.Equal(t, "Other", d.ProcessAndUpdateData("PlanCode"))
	require.Equal(t, "", d.ProcessAndUpdateData("PlanCode"))
	require.Equal(t, "07", Encode("PlanCode", "First"))
	require.Equal(t, "2a", Encode("PlanCode", "Other"))
}

func TestPlanMatchesStandaloneDecoder(t *testing.T) {
	for _, tc := range []struct{ typ, raw string }{
		{"Vec<Option<bool>>", "0c000102"}, {"(U8, U16)", "011234"},
		{"Compact<u32>", "0300000040"}, {"Vec<u8>", "0800ff"},
		{"String", "086162"}, {"HexBytes", "086162"}, {"[u8; 4]", "01020304"},
		{"H256", strings.Repeat("ab", 32)}, {"BitVec", "2401ff"}, {"BitVec", "00"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			r := RuntimeType{}
			codec, subType, err := r.GetCodec(tc.typ, 0)
			require.NoError(t, err)
			input := scaleBytes.ScaleBytes{Data: utiles.HexToBytes(tc.raw + "55")}
			opt := ScaleDecoderOption{SubType: subType}
			codec.Init(input, &opt)
			codec.Process()
			var d ScaleDecoder
			d.Init(input, nil)
			d.DuplicateName["public"] = 1
			value := d.ProcessAndUpdateData(tc.typ)
			require.Equal(t, codec.GetValue(), value)
			require.Equal(t, codec.GetData().Offset, d.Data.Offset)
			require.Equal(t, tc.raw, d.RawValue)
			// A BitVec decoder retains the exact bit count in its RawValue.
			// Compare both encoders with and without the original bytes.
			withOriginal := utiles.TrimHex(strings.ToLower(codec.(Encoder).Encode(value)))
			require.Equal(t, withOriginal, originalHex(d.RawValue).encode(tc.typ, value, nil))
			codec.Init(scaleBytes.EmptyScaleBytes(), &opt)
			want := utiles.TrimHex(strings.ToLower(codec.(Encoder).Encode(value)))
			require.Equal(t, want, Encode(tc.typ, value))
		})
	}
}

func TestPlanInvalidationDuringLookup(t *testing.T) {
	// Re-register during a cache miss to model an in-flight factory that
	// finishes after a registration has replaced the cache.
	regCustomKey("planreplace", func() Decoder {
		regCustomKey("planreplace", func() Decoder { return &U16{} })
		return &FixedU8{FixedLength: 1}
	})
	var d ScaleDecoder
	d.Init(scaleBytes.ScaleBytes{Data: []byte{'a', 0x34, 0x12}}, nil)
	require.Equal(t, "a", d.ProcessAndUpdateData("PlanReplace"))
	require.Equal(t, uint16(0x1234), d.ProcessAndUpdateData("PlanReplace"))
}

func TestScaleInfoRebuildsDuplicateNames(t *testing.T) {
	info := ScaleInfo{ScaleDecoder: new(ScaleDecoder)}
	item := SiType{Path: []string{"PlanDuplicate"}, Def: SiTypeDef{Composite: &SiTypeDefComposite{}}}
	for range 2 {
		info.ProcessSiType(map[int]SiType{0: item, 1: item})
		require.Equal(t, map[int]string{0: "PlanDuplicate@0", 1: "PlanDuplicate@1"}, info.RegisteredSiType)
		require.Nil(t, info.DuplicateName)
	}
}

func TestConcurrentPlanIsolation(t *testing.T) {
	RegCustomTypes(map[string]source.TypeStruct{
		"PlanRecord": {Type: "enum", TypeMapping: [][]string{{"Row", `[["n","U8"],["flag","bool"]]`}}},
	})
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			input := []byte{0, byte(i), 1}
			var d ScaleDecoder
			d.Init(scaleBytes.ScaleBytes{Data: input}, nil)
			v := d.ProcessAndUpdateData("PlanRecord")
			if raw := Encode("PlanRecord", v); raw != utiles.BytesToHex(input) {
				t.Errorf("row %d encoded as %s", i, raw)
			}
		}()
	}
	wg.Wait()
}
