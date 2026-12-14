package types

import (
	"encoding/binary"
	"reflect"
	"strings"

	"github.com/itering/scale.go/utiles"
	"github.com/shopspring/decimal"
)

func isNilInterface(value interface{}) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// Vec, FixedArray and U256 share element encoding. Only Vec has a length prefix.
type sliceEncoder struct {
	subType  string
	spec     int
	metadata *MetadataStruct
	fixedLen int
	prefixed bool
	original originalHex
}

func (e sliceEncoder) encode(value any) (string, bool) {
	switch v := value.(type) {
	case []any:
		return encodeSlice(e, v), true
	case []byte:
		return encodeSlice(e, v), true
	case []uint16:
		return encodeSlice(e, v), true
	case []uint32:
		return encodeSlice(e, v), true
	case []uint64:
		return encodeSlice(e, v), true
	case []bool:
		return encodeSlice(e, v), true
	case []int:
		return encodeSlice(e, v), true
	case []string:
		return encodeSlice(e, v), true
	case []decimal.Decimal:
		return encodeSlice(e, v), true
	case []map[string]any:
		return encodeSlice(e, v), true
	}
	// Preserve support for named slices and arbitrary user-defined elements.
	v := reflect.ValueOf(value)
	if v.Kind() != reflect.Slice {
		return "", false
	}
	return e.encodeItems(e.prefix(v.Len()), v.Len(), func(i int) any { return v.Index(i).Interface() }), true
}

func encodeSlice[T any](e sliceEncoder, values []T) string {
	prefix := e.prefix(len(values))
	if len(values) > 0 {
		switch any(values[0]).(type) {
		case byte, uint16, uint32, uint64, bool:
			if data, ok := e.primitiveBytes(values); ok {
				return prefix + utiles.BytesToHex(data)
			}
		}
	}
	return e.encodeItems(prefix, len(values), func(i int) any { return values[i] })
}

// Resolve aliases and version overrides before choosing a wire format.
func (e sliceEncoder) primitiveBytes(values any) ([]byte, bool) {
	r := RuntimeType{}
	decoder, _, err := r.GetCodec(e.subType, e.spec)
	if err != nil {
		return nil, false
	}
	switch decoder.(type) {
	case *U8:
		return packSlice[byte](values)
	case *U16:
		return packSlice[uint16](values)
	case *U32:
		return packSlice[uint32](values)
	case *U64:
		return packSlice[uint64](values)
	case *Bool:
		return packSlice[bool](values)
	}
	return nil, false
}

// Decoded vectors are []any. Batch them only when every element matches the
// codec exactly. Mixed and convertible values use the scalar encoder.
func packSlice[T byte | uint16 | uint32 | uint64 | bool](input any) ([]byte, bool) {
	values, ok := asTypedSlice[T](input)
	if !ok {
		return nil, false
	}
	if data, ok := any(values).([]byte); ok {
		return data, true
	}
	data, err := binary.Append(nil, binary.LittleEndian, values)
	if err != nil {
		panic(err)
	}
	return data, true
}

func (e sliceEncoder) prefix(n int) string {
	if e.prefixed {
		return Encode("Compact<u32>", n)
	}
	if n != e.fixedLen {
		panic("fixed length not match")
	}
	return ""
}

func (e sliceEncoder) encodeItems(prefix string, n int, at func(int) any) string {
	var raw strings.Builder
	raw.WriteString(prefix)
	original := e.original.after(prefix)
	for i := range n {
		item := original.at(raw.Len()-len(prefix)).encode(e.subType, at(i), &ScaleDecoderOption{Spec: e.spec, Metadata: e.metadata})
		if e.prefixed {
			item = utiles.TrimHex(item)
		}
		raw.WriteString(item)
	}
	return raw.String()
}
