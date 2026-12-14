package types

import "github.com/itering/scale.go/utiles"

// Select by resolved codec because a pallet or spec may override a name,
// and an alias may already have a subtype set by its factory.
type codecKind uint8

const (
	dynamicCodec codecKind = iota
	structCodec
	enumCodec
	vecCodec
	optionCodec
	compactU32Codec
	bytesCodec
	hexBytesCodec
	stringCodec
	fixedU8Codec
	hash256Codec
	bitVecCodec
)

type codecCacheEntry struct {
	factory CodecFactory
	subType string
	kind    codecKind
	fields  structPlan
	enum    *enumPlan
	element string
	length  int
}

func (c *codecCacheEntry) compile(decoder Decoder) {
	switch d := decoder.(type) {
	case *Struct:
		if d.TypeMapping != nil {
			c.kind, c.fields = structCodec, compileFields(d.TypeMapping)
		}
	case *Enum:
		if d.TypeMapping != nil || len(d.ValueList) > 0 {
			c.kind, c.enum = enumCodec, compileEnum(d)
		}
	case *Vec:
		c.kind, c.element = vecCodec, d.SubType
		if c.element == "" {
			c.element = c.subType
		}
	case *Option:
		c.kind, c.element = optionCodec, c.subType
		if c.element == "" {
			c.element = d.SubType
		}
	case *CompactU32:
		c.kind = compactU32Codec
	case *Bytes:
		c.kind = bytesCodec
	case *HexBytes:
		c.kind = hexBytesCodec
	case *String:
		c.kind = stringCodec
	case *FixedU8:
		c.kind, c.length = fixedU8Codec, d.FixedLength
	case *H256:
		c.kind = hash256Codec
	case *BitVec:
		c.kind = bitVecCodec
	}
}

func (c *codecCacheEntry) decode(s *ScaleDecoder) any {
	switch c.kind {
	case structCodec:
		return c.fields.decode(s, false)
	case enumCodec:
		return c.enum.decode(s, s.getNextU8(false), false)
	case vecCodec:
		s.SubType = c.element
		return s.decodeVec(false)
	case optionCodec:
		s.SubType = c.element
		return s.decodeOption(false)
	case compactU32Codec:
		var d CompactU32
		d.Data = s.Data
		d.process(false)
		s.Data = d.Data
		return d.Value
	case bytesCodec, stringCodec, hexBytesCodec:
		data := s.readByteVector(false)
		if c.kind == hexBytesCodec {
			return utiles.AddHex(utiles.BytesToHex(data))
		}
		return bytesValue(data)
	case fixedU8Codec:
		return bytesValue(s.Data.GetNextBytes(c.length))
	case hash256Codec:
		return utiles.AddHex(utiles.BytesToHex(s.Data.GetNextBytes(32)))
	case bitVecCodec:
		return s.decodeBitVec(false)
	}
	panic("missing decode plan")
}

func (c *codecCacheEntry) encode(data any, opt *ScaleDecoderOption, original originalHex) string {
	switch c.kind {
	case structCodec:
		return c.fields.encode(data, opt.Spec, opt.Metadata, original)
	case enumCodec:
		return c.enum.encode(data, opt.Spec, opt.Metadata, opt.ValueList, original)
	case vecCodec:
		opt.SubType = c.element
		v := Vec{ScaleDecoder{SubType: c.element, Spec: opt.Spec, Metadata: opt.Metadata}}
		return v.encode(data, original)
	case optionCodec:
		o := Option{ScaleDecoder{SubType: c.element, Spec: opt.Spec, Metadata: opt.Metadata}}
		return o.encode(data, original)
	case compactU32Codec:
		return new(CompactU32).Encode(data)
	case bytesCodec:
		return new(Bytes).Encode(data)
	case hexBytesCodec:
		return new(HexBytes).Encode(data)
	case stringCodec:
		return new(String).Encode(data)
	case fixedU8Codec:
		return new(FixedU8).Encode(data)
	case hash256Codec:
		return new(H256).Encode(data)
	case bitVecCodec:
		return encodeBitVec(data, string(original))
	}
	panic("missing encode plan")
}
