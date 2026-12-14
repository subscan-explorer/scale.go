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

func (e *Enum) Process() {
	e.Index = e.GetNextU8()
	if e.TypeMapping != nil {
		if e.isCLike() {
			e.Value = ""
			for i := len(e.TypeMapping.Names) - 1; i >= 0; i-- {
				if utiles.StringToInt(e.TypeMapping.Types[i]) == e.Index {
					e.Value = e.TypeMapping.Names[i]
					break
				}
			}
			return
		}
		if len(e.TypeMapping.Types) <= e.Index {
			panic(fmt.Errorf("type %s index out of range [%d] with length %d", e.TypeName, e.Index, len(e.TypeMapping.Types)))
		}
		if subType := e.TypeMapping.Types[e.Index]; subType != "" {
			// struct subType
			var typeMap [][]string
			if len(subType) > 4 && subType[0:2] == "[[" && json.Unmarshal([]byte(subType), &typeMap) == nil && len(typeMap) > 0 && len(typeMap[0]) == 2 {
				result := make(map[string]interface{})
				for _, v := range typeMap {
					result[v[0]] = e.ProcessAndUpdateData(v[1])
				}
				e.Value = map[string]interface{}{e.TypeMapping.Names[e.Index]: result}
				return
			}
			e.Value = map[string]interface{}{e.TypeMapping.Names[e.Index]: e.ProcessAndUpdateData(subType)}
			return
		}
	}
	if e.ValueList[e.Index] != "" {
		e.Value = e.ValueList[e.Index]
	}
}

func (e *Enum) Encode(data interface{}) string {
	// struct
	if e.TypeMapping != nil {
		if e.isCLike() {
			for k, v := range e.TypeMapping.Names {
				if v == utiles.ToString(data) {
					return utiles.U8Encode(utiles.StringToInt(e.TypeMapping.Types[k]))
				}
			}
		}
		switch dataValue := data.(type) {
		case map[string]interface{}:
			for enumKey, value := range dataValue {
				index := 0
				for k, v := range e.TypeMapping.Names {
					if v == enumKey {
						subType := e.TypeMapping.Types[k]
						var typeMap [][]string
						if len(subType) > 4 && subType[0:2] == "[[" && json.Unmarshal([]byte(subType), &typeMap) == nil && len(typeMap) > 0 && len(typeMap[0]) == 2 {
							var raw string
							valueStruct := value.(map[string]interface{})
							for _, st := range typeMap {
								raw += EncodeWithOpt(st[1], valueStruct[st[0]], &ScaleDecoderOption{Spec: e.Spec, Metadata: e.Metadata})
							}
							return utiles.U8Encode(index) + raw
						}
						return utiles.U8Encode(index) + EncodeWithOpt(subType, value, &ScaleDecoderOption{Spec: e.Spec, Metadata: e.Metadata})
					}
					index++
				}
			}
		case string:
			for index, v := range e.TypeMapping.Names {
				if v == dataValue {
					return utiles.U8Encode(index)
				}
			}
		}
	}
	for index, v := range e.ValueList {
		if utiles.ToString(data) == v {
			return utiles.U8Encode(index)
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
