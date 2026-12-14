package types

import "fmt"

type Option struct {
	ScaleDecoder
}

func (o *Option) Process() {
	o.Value = o.decodeOption(true)
}

func (s *ScaleDecoder) decodeOption(keepRaw bool) any {
	flag := s.nextBytes(1, keepRaw)
	if s.SubType == "" || len(flag) != 0 && flag[0] == 0 {
		return s.Value
	}
	if s.SubType == "bool" {
		return len(flag) != 0 && flag[0] == 1
	}
	return s.decodeValue(s.SubType, keepRaw)
}

func (o *Option) Encode(value interface{}) string {
	return o.encode(value, "")
}

func (o *Option) encode(value any, original originalHex) string {
	if v, ok := value.(string); ok && v == "" {
		return "00"
	}
	if isNilInterface(value) {
		return "00"
	}
	if o.SubType == "bool" {
		if value.(bool) {
			return "01"
		}
		return "02"
	}
	return "01" + original.after("01").encode(o.SubType, value, &ScaleDecoderOption{Spec: o.Spec, Metadata: o.Metadata})
}

func (o *Option) TypeStructString() string {
	return fmt.Sprintf("Option<%s>", getTypeStructString(o.SubType, o.RecursiveTime))
}
