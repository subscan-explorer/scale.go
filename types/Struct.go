package types

import (
	"fmt"
	"strings"
)

type Struct struct {
	ScaleDecoder
}

func (s *Struct) WithTypeMapping(typeMapping *TypeMapping) *Struct {
	s.TypeMapping = typeMapping
	return s
}

// Plans only contain layout information. Nested names are resolved at execution
// time so recursive types, module aliases and spec overrides still work.
type structPlan []fieldPlan

type fieldPlan struct {
	name, typeName string
	width          int
	read           func([]byte) any
}

func compileField(name, typeName string) fieldPlan {
	width, read := primitiveDecoder(typeName)
	return fieldPlan{name: name, typeName: typeName, width: width, read: read}
}

func compileFields(mapping *TypeMapping) structPlan {
	fields := make(structPlan, len(mapping.Names))
	for i, name := range mapping.Names {
		fields[i] = compileField(name, mapping.Types[i])
	}
	return fields
}

func (fields structPlan) decode(s *ScaleDecoder, keepRaw bool) map[string]any {
	result := make(map[string]any, len(fields))
	for _, f := range fields {
		switch {
		case keepRaw:
			result[f.name] = s.ProcessAndUpdateData(f.typeName)
		case f.read != nil:
			s.requireRemainingBytes(f.width)
			result[f.name] = f.read(s.Data.GetNextBytes(f.width))
		default:
			result[f.name] = s.decodeCodec(f.typeName)
		}
	}
	return result
}

func (fields structPlan) encode(value any, spec int, metadata *MetadataStruct, original originalHex) string {
	typed, ok := value.(map[string]any)
	if !ok {
		panic("invalid struct input")
	}
	var raw strings.Builder
	for _, f := range fields {
		raw.WriteString(original.at(raw.Len()).encode(f.typeName, typed[f.name], &ScaleDecoderOption{Spec: spec, Metadata: metadata}))
	}
	return raw.String()
}

func (s *Struct) Process() {
	result := make(map[string]any)
	if s.TypeMapping != nil {
		for k, v := range s.TypeMapping.Names {
			result[v] = s.ProcessAndUpdateData(s.TypeMapping.Types[k])
		}
	}
	s.Value = result
}

func (s *Struct) Encode(value interface{}) string {
	var fields structPlan
	if s.TypeMapping != nil {
		fields = compileFields(s.TypeMapping)
	}
	return fields.encode(value, s.Spec, s.Metadata, "")
}

func (s *Struct) TypeStructString() string {
	if s.TypeMapping != nil {
		var typeStrings []string
		s.RecursiveTime++
		for _, subType := range s.TypeMapping.Types {
			if s.RecursiveTime > limitRecursiveTime {
				return "Struct(...)"
			}
			typeStrings = append(typeStrings, getTypeStructString(subType, s.RecursiveTime))
		}
		return fmt.Sprintf("Struct(%s)", strings.Join(typeStrings, ","))
	}
	return s.ScaleDecoder.TypeString
}
