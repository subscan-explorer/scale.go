package types

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
)

type Enum struct {
	ScaleDecoder
	ValueList []string `json:"value_list"`
	Index     int      `json:"index"`
}

func (e *Enum) WithValueList(valueList []string) *Enum {
	e.ValueList = valueList
	return e
}

func (e *Enum) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	e.Index = 0
	if option != nil && len(e.ValueList) == 0 {
		e.ValueList = option.ValueList
	}
	e.ScaleDecoder.Init(data, option)
}

// C-like enums store decimal discriminants in place of payload types.
func (e *Enum) isCLike() bool {
	for _, t := range e.TypeMapping.Types {
		if t == "" {
			return false
		}
		for i := 0; i < len(t); i++ {
			if t[i] < '0' || t[i] > '9' {
				return false
			}
		}
	}
	return true
}

type enumPlan struct {
	mapping *TypeMapping
	values  []string
	byName  map[string]int
	numeric map[int]string
	inline  map[int]structPlan
}

func compileEnum(e *Enum) *enumPlan {
	p := &enumPlan{mapping: e.TypeMapping, values: e.ValueList}
	if p.mapping == nil {
		return p
	}
	p.byName = make(map[string]int, len(p.mapping.Names))
	for i, name := range p.mapping.Names {
		if _, exists := p.byName[name]; !exists {
			p.byName[name] = i
		}
	}
	if e.isCLike() {
		p.numeric = make(map[int]string, len(p.mapping.Names))
		for i, name := range p.mapping.Names {
			// The last name wins for duplicate discriminants.
			p.numeric[utiles.StringToInt(p.mapping.Types[i])] = name
		}
		return p
	}
	for i, t := range p.mapping.Types {
		if !strings.HasPrefix(t, "[[") {
			continue
		}
		var pairs [][]string
		if json.Unmarshal([]byte(t), &pairs) != nil || len(pairs) == 0 || len(pairs[0]) != 2 {
			continue
		}
		fields := make(structPlan, len(pairs))
		for j, pair := range pairs {
			if len(pair) < 2 {
				// Leave malformed variants on the dynamic error path.
				fields = nil
				break
			}
			fields[j] = compileField(pair[0], pair[1])
		}
		if p.inline == nil {
			p.inline = make(map[int]structPlan)
		}
		p.inline[i] = fields
	}
	return p
}

func (e *Enum) Process() {
	e.Index = e.GetNextU8()
	e.Value = compileEnum(e).decode(&e.ScaleDecoder, e.Index, true)
}

func (p *enumPlan) decode(s *ScaleDecoder, index int, keepRaw bool) any {
	if p.numeric != nil {
		return p.numeric[index]
	}
	if p.mapping != nil {
		if index >= len(p.mapping.Types) {
			panic(fmt.Errorf("type %s index out of range [%d] with length %d", s.TypeName, index, len(p.mapping.Types)))
		}
		if subType := p.mapping.Types[index]; subType != "" {
			var value any
			if fields := p.inline[index]; fields != nil {
				value = fields.decode(s, keepRaw)
			} else {
				value = s.decodeValue(subType, keepRaw)
			}
			return map[string]any{p.mapping.Names[index]: value}
		}
	}
	if name := p.values[index]; name != "" {
		return name
	}
	return s.Value
}

func (e *Enum) Encode(data interface{}) string {
	return compileEnum(e).encode(data, e.Spec, e.Metadata, e.ValueList, "")
}

func (p *enumPlan) encode(data any, spec int, metadata *MetadataStruct, values []string, original originalHex) string {
	if p.numeric != nil {
		if index, ok := p.byName[utiles.ToString(data)]; ok {
			return utiles.U8Encode(utiles.StringToInt(p.mapping.Types[index]))
		}
	}
	switch typed := data.(type) {
	case map[string]any:
		for key, value := range typed {
			i, ok := p.byName[key]
			if !ok {
				continue
			}
			prefix := utiles.U8Encode(i)
			payload := original.after(prefix)
			if fields := p.inline[i]; fields != nil {
				return prefix + fields.encode(value, spec, metadata, payload)
			}
			return prefix + payload.encode(p.mapping.Types[i], value, &ScaleDecoderOption{Spec: spec, Metadata: metadata})
		}
	case string:
		if index, ok := p.byName[typed]; ok {
			return utiles.U8Encode(index)
		}
	}
	if len(p.values) != 0 {
		values = p.values
	}
	if len(values) != 0 {
		name := utiles.ToString(data)
		for i, v := range values {
			if v == name {
				return utiles.U8Encode(i)
			}
		}
	}
	return ""
}

func (e *Enum) TypeStructString() string {
	if e.TypeMapping != nil {
		var typeStrings []string
		e.RecursiveTime++
		for _, subType := range e.TypeMapping.Types {
			if e.RecursiveTime > limitRecursiveTime {
				return "Enum(...)"
			}
			typeStrings = append(typeStrings, getTypeStructString(subType, e.RecursiveTime))
		}
		return fmt.Sprintf("Enum(%s)", strings.Join(typeStrings, ","))
	}
	if e.ValueList != nil {
		return fmt.Sprintf("Enum(%s)", strings.Join(e.ValueList, ","))
	}
	return e.ScaleDecoder.TypeString
}
