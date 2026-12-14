package types

import (
	"fmt"
	"strings"

	"github.com/itering/scale.go/types/scaleBytes"
)

type Vec struct {
	ScaleDecoder
}

const maxVecLength = 512 * 1024

// Use an existing typed slice or unpack a decoded []any without reflection.
// Never coerce mixed elements or turn a nil vector into an empty slice.
func asTypedSlice[T any](input any) ([]T, bool) {
	if values, ok := input.([]T); ok {
		return values, true
	}
	items, ok := input.([]any)
	if !ok || items == nil {
		return nil, ok
	}
	values := make([]T, len(items))
	for i, item := range items {
		values[i], ok = item.(T)
		if !ok {
			return nil, false
		}
	}
	return values, true
}

func (v *Vec) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	if v.SubType != "" && option != nil {
		option.SubType = v.SubType
	}
	v.ScaleDecoder.Init(data, option)
}

func (v *Vec) Process() {
	v.Value = v.decodeVec(true)
}

func (s *ScaleDecoder) decodeVec(keepRaw bool) []any {
	elementCount := s.decodeValue("Compact<u32>", keepRaw).(int)
	if elementCount > maxVecLength {
		panic(fmt.Sprintf("Vec length %d exceeds %d with subType %s", elementCount, maxVecLength, s.SubType))
	}
	return s.processElements(s.SubType, elementCount, keepRaw)
}

func (v *Vec) Encode(value interface{}) string {
	return v.encode(value, "")
}

func (v *Vec) encode(value any, original originalHex) string {
	if v, ok := value.(string); ok {
		if v == "" {
			return Encode("Compact<u32>", 0)
		}
		panic(fmt.Errorf("invalid vec input"))
	}
	if value == nil {
		return Encode("Compact<u32>", 0)
	}
	encoder := sliceEncoder{subType: v.SubType, spec: v.Spec, metadata: v.Metadata, prefixed: true, original: original}
	raw, ok := encoder.encode(value)
	if !ok {
		panic(fmt.Errorf("invalid vec input"))
	}
	return raw
}

func (v *Vec) TypeStructString() string {
	return fmt.Sprintf("Vec<%s>", getTypeStructString(v.SubType, v.RecursiveTime))
}

type BoundedVec struct {
	Vec
}

// Init BoundedVec<Type, Size> to Vec<Type>
// https://github.com/paritytech/substrate/pull/8556
func (v *BoundedVec) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	if option != nil {
		if BoundedArr := strings.Split(option.SubType, ","); len(BoundedArr) >= 2 {
			size := BoundedArr[len(BoundedArr)-1]
			v.SubType = strings.Replace(option.SubType, fmt.Sprintf(",%s", size), "", 1)
			option.SubType = v.SubType
		}
	}
	v.ScaleDecoder.Init(data, option)
}

// WeakBoundedVec https://github.com/paritytech/substrate/pull/8842
type WeakBoundedVec struct {
	BoundedVec
}
