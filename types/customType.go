package types

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/itering/scale.go/source"
	"github.com/itering/scale.go/types/convert"
	"github.com/itering/scale.go/utiles"
)

func newStruct(names, typeString []string) *TypeMapping {
	if len(names) != len(typeString) {
		panic("init newStruct names and typeString length not equal")
	}
	if len(names) == 0 {
		return nil
	}
	return &TypeMapping{Names: names, Types: typeString}
}

// Compare declarations without expanding their children through the default
// registry. For example, an older Option<Royalty> can look like the current
// Option<Vec<RoyaltyInfo>> when the current Royalty aliases that vector.
func samePortableDefinition(a, b source.TypeStruct) bool {
	return a.Type == b.Type && a.TypeString == b.TypeString && a.BitLength == b.BitLength &&
		slices.Equal(a.ValueList, b.ValueList) &&
		slices.EqualFunc(a.TypeMapping, b.TypeMapping, slices.Equal[[]string])
}

// RegCustomTypes registers custom codecs and spec-specific portable types.
func RegCustomTypes(registry map[string]source.TypeStruct) {
	resetCodecCacheOnExit := false
	registerCustomKey := func(key string, factory CodecFactory) {
		regCustomKey(key, factory, false)
		resetCodecCacheOnExit = true
	}

	for key := range registry {
		typeStruct := registry[key]
		if typeStruct.V14 {
			V14TypesLock.Lock()
			base, ok := V14Types[key]
			if !ok {
				V14Types[key] = typeStruct
			}
			V14TypesLock.Unlock()
			if ok {
				if typeStruct.SpecVec == 0 || samePortableDefinition(base, typeStruct) {
					continue
				}
				key = fmt.Sprintf("%s#%d-%d", key, typeStruct.SpecVec, typeStruct.SpecVec)
			}
		}
		key = strings.ToLower(key)
		switch typeStruct.Type {
		case "string":
			typeString := convert.ConvertType(typeStruct.TypeString)
			TypeRegistryLock.RLock()
			instant := TypeRegistry[strings.ToLower(typeString)]
			TypeRegistryLock.RUnlock()
			if instant != nil {
				registerCustomKey(key, instant)
				continue
			}

			// Explained
			if explainedType, ok := registry[typeString]; ok {
				if explainedType.Type == "string" {
					TypeRegistryLock.RLock()
					instant = TypeRegistry[strings.ToLower(explainedType.TypeString)]
					TypeRegistryLock.RUnlock()
					if instant != nil {
						registerCustomKey(key, instant)
						continue
					}
				} else {
					RegCustomTypes(map[string]source.TypeStruct{key: registry[typeString]})
				}
			}

			// subtype vec|option
			if typeString[len(typeString)-1:] == ">" {
				typeParts := genericTypePattern.FindStringSubmatch(typeString)
				if len(typeParts) > 2 {
					if strings.EqualFold(typeParts[1], "vec") {
						subType := typeParts[2]
						registerCustomKey(key, func() Decoder {
							v := Vec{}
							v.SubType = subType
							return &v
						})
						continue
					} else if strings.EqualFold(typeParts[1], "option") {
						subType := typeParts[2]
						registerCustomKey(key, func() Decoder {
							v := Option{}
							v.SubType = subType
							return &v
						})
						continue
					} else if strings.EqualFold(typeParts[1], "compact") {
						subType := typeParts[2]
						registerCustomKey(key, func() Decoder {
							v := Compact{}
							v.SubType = subType
							return &v
						})
						continue
					} else if strings.EqualFold(typeParts[1], "BTreeMap") {
						subType := typeParts[2]
						registerCustomKey(key, func() Decoder {
							v := BTreeMap{}
							v.SubType = subType
							return &v
						})
						continue
					} else if strings.EqualFold(typeParts[1], "BTreeSet") {
						subType := typeParts[2]
						registerCustomKey(key, func() Decoder {
							v := BTreeSet{}
							v.SubType = subType
							return &v
						})
						continue
					}
				}

			}

			// Tuple
			if typeString != "()" && string(typeString[0]) == "(" && typeString[len(typeString)-1:] == ")" {
				subType := typeString
				registerCustomKey(key, func() Decoder {
					s := Struct{}
					s.TypeString = subType
					s.buildStruct()
					return &s
				})
				continue
			}

			// Array
			if typeString != "[]" && string(typeString[0]) == "[" && typeString[len(typeString)-1:] == "]" {
				if typePart := strings.Split(typeString[1:len(typeString)-1], ";"); len(typePart) == 2 {
					length := utiles.StringToInt(strings.TrimSpace(typePart[1]))
					subType := strings.TrimSpace(typePart[0])
					registerCustomKey(key, func() Decoder {
						fixed := FixedArray{FixedLength: length, SubType: subType}
						return &fixed
					})
					continue
				}
			}
			// result
			if strings.HasPrefix(typeString, "Result<") && strings.HasSuffix(typeString, ">") {
				reg := regexp.MustCompile("^Result<(.+)>$")
				typeParts := reg.FindStringSubmatch(typeString)
				if len(typeParts) > 1 {
					subType := typeParts[1]
					registerCustomKey(key, func() Decoder {
						r := Result{}
						r.SubType = subType
						return &r
					})
					continue
				}
			}
		case "struct":
			var names, typeStrings []string
			for _, v := range typeStruct.TypeMapping {
				names = append(names, v[0])
				typeStrings = append(typeStrings, v[1])
			}
			subTypeMapping := newStruct(names, typeStrings)
			registerCustomKey(key, func() Decoder {
				s := Struct{}
				s.TypeMapping = subTypeMapping
				return &s
			})
			continue
		case "enum":
			var names, typeStrings []string
			for _, v := range typeStruct.TypeMapping {
				names = append(names, v[0])
				typeStrings = append(typeStrings, v[1])
			}
			subTypeMapping := newStruct(names, typeStrings)
			valueList := typeStruct.ValueList
			registerCustomKey(key, func() Decoder {
				e := Enum{ValueList: valueList}
				e.TypeMapping = subTypeMapping
				return &e
			})
			continue
		case "set":
			valueList := typeStruct.ValueList
			bitLength := typeStruct.BitLength
			registerCustomKey(key, func() Decoder {
				return &Set{ValueList: valueList, BitLength: bitLength}
			})
			continue
		}
	}

	if resetCodecCacheOnExit {
		resetCodecCache()
	}
}

func regCustomKey(key string, factory CodecFactory, reset ...bool) {
	slice := strings.Split(key, "#")
	if len(slice) == 2 { // for Special
		special := Special{Registry: factory, Version: []int{0, 99999999}}
		if version := strings.Split(slice[1], "-"); len(version) == 2 {
			special.Version[0] = utiles.StringToInt(version[0])
			if version[1] != "?" {
				special.Version[1] = utiles.StringToInt(version[1])
			}
		}
		specialRegistryLock.RLock()
		instant, ok := specialRegistry[slice[0]]
		specialRegistryLock.RUnlock()
		if ok {
			instant = append(instant, special)
		} else {
			instant = []Special{special}
		}
		specialRegistryLock.Lock()
		specialRegistry[slice[0]] = instant
		specialRegistryLock.Unlock()
	} else {
		TypeRegistryLock.Lock()
		TypeRegistry[key] = factory
		TypeRegistryLock.Unlock()
	}
	shouldReset := true
	if len(reset) > 0 {
		shouldReset = reset[0]
	}
	if shouldReset {
		resetCodecCache()
	}

}
