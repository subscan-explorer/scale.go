package types

import (
	"strings"

	"github.com/itering/scale.go/utiles"
)

type Bytes struct{ ScaleDecoder }

func (b *Bytes) Process() {
	b.Value = bytesValue(b.readByteVector(true))
}

func (s *ScaleDecoder) readByteVector(keepRaw bool) []byte {
	length := s.decodeValue("Compact<u32>", keepRaw).(int)
	return s.nextBytes(length, keepRaw)
}

func bytesValue(value []byte) string {
	if utiles.IsASCII(value) {
		return string(value)
	}
	return utiles.AddHex(utiles.BytesToHex(value))
}

func (b *Bytes) Encode(value interface{}) string {
	valueStr, ok := value.(string)
	if !ok {
		panic("invalid bytes input")
	}

	if strings.HasPrefix(valueStr, "0x") {
		valueStr = utiles.TrimHex(valueStr)
		if len(valueStr)%2 == 1 {
			valueStr += "0"
		}
	} else {
		valueStr = utiles.BytesToHex([]byte(valueStr))
	}
	return Encode("Compact<u32>", len(utiles.TrimHex(valueStr))/2) + valueStr
}

func (b *Bytes) TypeStructString() string {
	return "Bytes"
}

type HexBytes struct{ ScaleDecoder }

func (h *HexBytes) Process() {
	h.Value = utiles.AddHex(utiles.BytesToHex(h.readByteVector(true)))
}

func (h *HexBytes) Encode(value interface{}) string {
	valueStr, ok := value.(string)
	if !ok {
		panic("invalid hexbytes input")
	}
	valueStr = utiles.TrimHex(valueStr)
	if len(valueStr)%2 == 1 {
		valueStr += "0"
	}
	return Encode("Compact<u32>", len(utiles.TrimHex(valueStr))/2) + valueStr
}

func (h *HexBytes) TypeStructString() string {
	return "Bytes"
}

type String struct{ Bytes }

func (s *String) Encode(value interface{}) string {
	valueStr, ok := value.(string)
	if !ok {
		panic("invalid string input")
	}
	bytes := []byte(valueStr)
	return Encode("Compact<u32>", len(bytes)) + utiles.BytesToHex(bytes)
}

func (s *String) TypeStructString() string {
	return "String"
}
