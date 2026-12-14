package types

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"

	"github.com/itering/scale.go/internal/codec"
	"github.com/itering/scale.go/source"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
)

const limitRecursiveTime = 5

type ScaleDecoderOption struct {
	Spec             int
	SubType          string
	Module           string
	ValueList        []string
	Metadata         *MetadataStruct
	FixedLength      int
	SignedExtensions []SignedExtension `json:"signed_extensions"`
	AdditionalCheck  []string
	TypeName         string
	recursiveTime    int
}

type TypeMapping struct {
	Names []string
	Types []string
}

type SignedExtension struct {
	Name             string             `json:"name"`
	AdditionalSigned []AdditionalSigned `json:"additional_signed"`
}

type AdditionalSigned struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type Decoder interface {
	Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption)
	Process()
	TypeStructString() string
	GetData() scaleBytes.ScaleBytes
	GetInternalCall() []string
	GetValue() interface{}
}

type TypeMappingGetter interface {
	GetTypeMapping() *TypeMapping
}

type Encoder interface {
	Encode(interface{}) string
}

type ScaleDecoder struct {
	Data             scaleBytes.ScaleBytes `json:"-"`
	TypeString       string                `json:"-"`
	SubType          string                `json:"-"`
	Value            interface{}           `json:"-"`
	RawValue         string                `json:"-"`
	TypeMapping      *TypeMapping          `json:"-"`
	Metadata         *MetadataStruct       `json:"-"`
	Spec             int                   `json:"-"`
	Module           string                `json:"-"`
	DuplicateName    map[string]int        `json:"-"`
	TypeName         string                `json:"-"`
	RegisteredSiType map[int]string        `json:"-"`
	InternalCall     []string              `json:"-"`
	RecursiveTime    int                   `json:"-"`
}

func (s *ScaleDecoder) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	if option != nil {
		if option.Metadata != nil {
			s.Metadata = option.Metadata
		}
		if option.SubType != "" {
			s.SubType = option.SubType
		}
		if option.Spec != 0 {
			s.Spec = option.Spec
		}
		if option.Module != "" {
			s.Module = option.Module
		}
		if option.TypeName != "" {
			s.TypeName = option.TypeName
		}
		s.RecursiveTime = option.recursiveTime
	}
	// Public and custom decoders may write to this map after Init. Internal
	// plans bypass Init and only allocate it when processing portable types.
	if len(s.DuplicateName) == 0 {
		s.DuplicateName = make(map[string]int)
	}
	s.Data = data
	s.RawValue = ""
	s.Value = nil
	if s.TypeMapping == nil && s.TypeString != "" {
		s.buildStruct()
	}
}

func (s *ScaleDecoder) Process() {}

func (s *ScaleDecoder) Encode(interface{}) string {
	panic(fmt.Sprintf("not found base type %s", s.TypeName))
}

func (s *ScaleDecoder) GetData() scaleBytes.ScaleBytes {
	return s.Data
}

func (s *ScaleDecoder) GetInternalCall() []string {
	return s.InternalCall
}

func (s *ScaleDecoder) GetValue() interface{} {
	return s.Value
}

func (s *ScaleDecoder) GetTypeMapping() *TypeMapping {
	return s.TypeMapping
}

// TypeStructString Type Struct string
func (s *ScaleDecoder) TypeStructString() string {
	return s.TypeName
}

func (s *ScaleDecoder) NextBytes(length int) []byte {
	return s.nextBytes(length, true)
}

func (s *ScaleDecoder) nextBytes(length int, keepRaw bool) []byte {
	data := s.Data.GetNextBytes(length)
	if keepRaw {
		s.RawValue += utiles.BytesToHex(data)
	}
	return data
}

func (s *ScaleDecoder) GetNextU8() int {
	return s.getNextU8(true)
}

func (s *ScaleDecoder) getNextU8(keepRaw bool) int {
	b := s.nextBytes(1, keepRaw)
	if len(b) > 0 {
		return int(b[0])
	}
	return 0
}

func (s *ScaleDecoder) getNextBool() bool {
	data := s.NextBytes(1)
	return len(data) == 1 && data[0] == 1
}

// func (s *ScaleDecoder) reset() {
// 	s.Data.Data = []byte{}
// 	s.Data.Offset = 0
// }

func (s *ScaleDecoder) buildStruct() {
	if s.TypeString != "" && string(s.TypeString[0]) == "(" && s.TypeString[len(s.TypeString)-1:] == ")" {

		var names, types []string
		reg := regexp.MustCompile(`[\<\(](.*?)[\>\)]`)
		typeString := s.TypeString[1 : len(s.TypeString)-1]
		typeParts := reg.FindAllString(typeString, -1)
		for _, part := range typeParts {
			typeString = strings.ReplaceAll(typeString, part, strings.ReplaceAll(part, ",", "#"))
		}

		for k, v := range strings.Split(typeString, ",") {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			types = append(types, strings.ReplaceAll(strings.TrimSpace(v), "#", ","))
			names = append(names, fmt.Sprintf("col%d", k+1))
		}

		s.TypeMapping = &TypeMapping{Names: names, Types: types}
	}
}

func (s *ScaleDecoder) ProcessAndUpdateData(typeString string) interface{} {
	return s.decodeValue(typeString, true)
}

// A nested value needs no hex copy when only its enclosing RawValue is visible.
func (s *ScaleDecoder) decodeValue(typeString string, keepRaw bool) any {
	start := s.Data.Offset
	var value any
	if width, read := primitiveDecoder(typeString); read != nil {
		s.requireRemainingBytes(width)
		value = read(s.Data.GetNextBytes(width))
	} else {
		value = s.decodeCodec(typeString)
	}
	if keepRaw {
		s.RawValue = utiles.BytesToHex(s.Data.Data[start:s.Data.Offset])
	}
	return value
}

func (s *ScaleDecoder) decodeCodec(typeString string) any {
	r := RuntimeType{Module: s.Module}
	decoder, entry, err := r.lookupCodec(typeString, s.Spec, true)
	if err != nil {
		panic(fmt.Sprintf("Not found decoder class %s", typeString))
	}

	// Commit the cursor and nested calls only on success. A plan never retains
	// the input, the metadata or a mutable decoder between invocations.
	if entry.kind != dynamicCodec {
		child := ScaleDecoder{Data: s.Data, Metadata: s.Metadata, Spec: s.Spec, Module: s.Module, TypeName: typeString}
		value := entry.decode(&child)
		s.Data = child.Data
		s.InternalCall = append(s.InternalCall, child.InternalCall...)
		return value
	}
	option := ScaleDecoderOption{SubType: entry.subType, Spec: s.Spec, Metadata: s.Metadata, Module: s.Module, TypeName: typeString}
	decoder.Init(s.Data, &option)
	decoder.Process()
	s.Data = decoder.GetData()
	s.InternalCall = append(s.InternalCall, decoder.GetInternalCall()...)
	return decoder.GetValue()
}

func primitiveDecoder(typeString string) (int, func([]byte) any) {
	switch typeString {
	case "u8", "U8":
		return 1, func(b []byte) any { return int(b[0]) }
	case "u16", "U16":
		return 2, func(b []byte) any { return binary.LittleEndian.Uint16(b) }
	case "u32", "U32":
		return 4, func(b []byte) any { return binary.LittleEndian.Uint32(b) }
	case "u64", "U64":
		return 8, func(b []byte) any { return binary.LittleEndian.Uint64(b) }
	}
	if len(typeString) == 4 && strings.EqualFold(typeString, "bool") {
		return 1, func(b []byte) any { return b[0] == 1 }
	}
	return 0, nil
}

// processElements preserves the last element's RawValue, just like repeated
// ProcessAndUpdateData calls. Truncated input follows the usual error path.
func (s *ScaleDecoder) processElements(subType string, count int, keepRaw bool) []any {
	if count <= 0 {
		return nil
	}
	remaining := s.Data.GetRemainingLength()
	if width, read := primitiveDecoder(subType); read != nil && count <= remaining/width {
		data := s.Data.GetNextBytes(count * width)
		result := make([]any, count)
		for i := range result {
			result[i] = read(data[i*width:])
		}
		if keepRaw {
			s.RawValue = utiles.BytesToHex(data[len(data)-width:])
		}
		return result
	}

	// Bound the reservation by the input, even for a malformed length prefix.
	result := make([]any, 0, min(count, remaining))
	for range count {
		result = append(result, s.decodeValue(subType, keepRaw))
	}
	return result
}

func (s *ScaleDecoder) requireRemainingBytes(length int) {
	if s.Data.GetRemainingLength() < length {
		panic(fmt.Sprintf("scale bytes underflow: need %d bytes from offset %d, only %d remaining", length, s.Data.Offset, s.Data.GetRemainingLength()))
	}
}

func Encode(typeString string, data interface{}) string {
	return EncodeWithOpt(typeString, data, nil)
}

func EncodeWithOpt(typeString string, data interface{}, opt *ScaleDecoderOption) string {
	if arg, ok := data.(codec.Argument); ok {
		return originalHex(arg.Raw).encode(typeString, arg.Value, opt)
	}
	return originalHex("").encode(typeString, data, opt)
}

func (original originalHex) encode(typeString string, data any, opt *ScaleDecoderOption) string {
	r := RuntimeType{}
	if strings.EqualFold(typeString, "Null") {
		return ""
	}
	if opt == nil {
		opt = &ScaleDecoderOption{Spec: -1}
	}
	opt.TypeName = typeString
	decoder, entry, err := r.lookupCodec(typeString, opt.Spec, true)
	if err != nil {
		panic(fmt.Sprintf("Not found decoder class %s", typeString))
	}
	opt.SubType = entry.subType
	if data == nil {
		data = ""
	}
	var raw string
	if entry.kind != dynamicCodec {
		raw = entry.encode(data, opt, original)
	} else {
		decoder.Init(scaleBytes.EmptyScaleBytes(), opt)
		encoder, ok := decoder.(Encoder)
		if !ok {
			panic(fmt.Sprintf("%s not implement Encode function", typeString))
		}
		raw = original.encodeDynamic(encoder, data)
	}
	return utiles.TrimHex(strings.ToLower(raw))
}

func EqTypeStringWithTypeStruct(typeString string, dest *source.TypeStruct) bool {
	typeName := getTypeStructString(typeString, 0)
	if typeName == "" {
		return true
	}
	switch dest.Type {
	case "struct":
		var typeStrings []string
		for _, v := range dest.TypeMapping {
			typeStrings = append(typeStrings, v[1])
		}
		return typeName == strings.Join(typeStrings, "")
	case "enum":
		if len(dest.ValueList) > 0 {
			return typeName == strings.Join(dest.ValueList, "")
		}
		var typeStrings []string
		for _, v := range dest.TypeMapping {
			typeStrings = append(typeStrings, v[1])
		}
		return typeName == strings.Join(typeStrings, "")
	case "string":
		return typeName == getTypeStructString(dest.TypeString, 0)
	}
	return true
}

// getTypeStructString get type struct string
func getTypeStructString(typeString string, recursiveTime int) string {
	r := RuntimeType{}
	decoder, subType, err := r.GetCodec(typeString, 0)
	if err != nil {
		return ""
	}
	opt := &ScaleDecoderOption{SubType: subType, TypeName: typeString, recursiveTime: recursiveTime}
	decoder.Init(scaleBytes.EmptyScaleBytes(), opt)
	return decoder.TypeStructString()
}

// Eq check type string is equal
func Eq(typeString, destTypeString string) bool {
	return strings.EqualFold(getTypeStructString(typeString, 0), getTypeStructString(destTypeString, 0))
}
