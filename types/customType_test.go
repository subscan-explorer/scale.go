package types

import (
	"fmt"
	"sync"
	"testing"

	"github.com/itering/scale.go/source"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/stretchr/testify/require"
)

func TestPortableMarketPolicyAcrossSpecs(t *testing.T) {
	// Enjin Matrix changed Royalty from a record to a list of RoyaltyInfo.
	// Use short names and two u16 fields to isolate the change in layout.
	register := func(spec int) {
		u16 := SiTypeDefPrimitive("U16")
		record := &SiTypeDefComposite{Fields: []SiField{{Name: "who", Type: 0}, {Name: "share", Type: 0}}}
		royalty := record
		if spec == 1044 {
			royalty = &SiTypeDefComposite{Fields: []SiField{{Type: 2}}}
		}
		info := ScaleInfo{ScaleDecoder: &ScaleDecoder{Spec: spec}, V14: true}
		info.ProcessSiType(map[int]SiType{
			0: {Def: SiTypeDef{Primitive: &u16}},
			1: {Path: []string{"RoyaltyInfo"}, Def: SiTypeDef{Composite: record}},
			2: {Def: SiTypeDef{Sequence: &SiTypeDefSequence{Type: 1}}},
			3: {Path: []string{"Royalty"}, Def: SiTypeDef{Composite: royalty}},
			4: {Path: []string{"Option"}, Params: []SiTypeParameter{{Type: 3}}, Def: SiTypeDef{Variant: &SiTypeDefVariant{}}},
			5: {Path: []string{"MarketPolicy"}, Def: SiTypeDef{Composite: &SiTypeDefComposite{Fields: []SiField{{Type: 4}}}}},
		})
	}
	for _, order := range [][2]int{{1044, 1012}, {1012, 1044}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			Clean()
			t.Cleanup(Clean)
			register(order[0])
			register(order[1])
			for _, spec := range []int{1012, 1044, 1012} {
				raw := "0100002a00"
				var want any = map[string]any{"who": uint16(0), "share": uint16(42)}
				if spec == 1044 {
					raw, want = "010400002a00", []any{want}
				}
				opt := &ScaleDecoderOption{Spec: spec}
				var d ScaleDecoder
				d.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(raw)}, opt)
				got := d.ProcessAndUpdateData("MarketPolicy")
				require.Equal(t, want, got)
				require.Equal(t, raw, d.RawValue)
				require.Equal(t, raw, EncodeWithOpt("MarketPolicy", got, opt))
			}
		})
	}
}

func TestPortableBatchSkipsOnlyUnchangedTypes(t *testing.T) {
	Clean()
	t.Cleanup(Clean)
	register := func(spec int, amount string) {
		RegCustomTypes(map[string]source.TypeStruct{
			"BatchFlag":   {Type: "string", TypeString: "bool", V14: true, SpecVec: spec},
			"BatchAmount": {Type: "string", TypeString: amount, V14: true, SpecVec: spec},
		})
	}
	register(2, "u32")
	// Warm the cache before discovering the older spec.
	opt := &ScaleDecoderOption{Spec: 1}
	require.Equal(t, "2a000000", EncodeWithOpt("BatchAmount", 42, opt))
	register(1, "u16")
	require.Equal(t, "2a00", EncodeWithOpt("BatchAmount", 42, opt))
	require.Equal(t, "2a000000", EncodeWithOpt("BatchAmount", 42, &ScaleDecoderOption{Spec: 2}))
}

func TestRegCustomTypesConcurrency(t *testing.T) {
	wg := sync.WaitGroup{}
	for count := 1; count <= 101; count++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			RegCustomTypes(map[string]source.TypeStruct{fmt.Sprintf("%d", count): {Type: "string", TypeString: "u32"}})
		}()
	}

	wg.Wait()
}

func TestCodecCacheConcurrency(t *testing.T) {
	RegCustomTypes(map[string]source.TypeStruct{
		"MyVec": {Type: "string", TypeString: "Vec<U32>"},
	})
	raw := "080100000002000000"
	errCh := make(chan error, 1000)
	wg := sync.WaitGroup{}
	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := ScaleDecoder{}
			m.Init(scaleBytes.ScaleBytes{Data: utiles.HexToBytes(raw)}, nil)
			result := m.ProcessAndUpdateData("MyVec")
			values, ok := result.([]interface{})
			if !ok || len(values) != 2 {
				errCh <- fmt.Errorf("decode mismatch: %v", result)
				return
			}
			encoded := Encode("MyVec", []interface{}{1, 2})
			if encoded != raw {
				errCh <- fmt.Errorf("encode mismatch: %s", encoded)
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

func TestRegCustomTypesResetsCodecCacheAfterBulkRegister(t *testing.T) {
	r := RuntimeType{}
	_, _, err := r.GetCodec("U32", 0)
	if err != nil {
		t.Fatal(err)
	}
	codecCacheLock.RLock()
	before := len(codecCache)
	codecCacheLock.RUnlock()
	if before == 0 {
		t.Fatal("expected codec cache to contain entries before custom registration")
	}
	RegCustomTypes(map[string]source.TypeStruct{
		"CacheResetTypeA": {Type: "string", TypeString: "u32"},
		"CacheResetTypeB": {Type: "string", TypeString: "u64"},
	})
	codecCacheLock.RLock()
	after := len(codecCache)
	codecCacheLock.RUnlock()
	if after != 0 {
		t.Fatalf("expected codec cache to be reset after bulk registration, got %d entries", after)
	}
}
