package types

import (
	"encoding/hex"
	"strings"
)

// originalHex starts at the field currently being encoded. Never copy bytes
// from it into the output. A BitVec can use its prefix to resolve padding.
type originalHex string

func (raw originalHex) at(offset int) originalHex {
	if offset >= len(raw) {
		return ""
	}
	return raw[offset:]
}

func (raw originalHex) after(prefix string) originalHex {
	if !strings.HasPrefix(string(raw), prefix) {
		return ""
	}
	return raw[len(prefix):]
}

// The public Encoder interface also allows custom implementations. Only
// built-in containers need the original position of their nested fields.
func (raw originalHex) encodeDynamic(encoder Encoder, data any) string {
	if raw != "" {
		switch e := encoder.(type) {
		case *Call:
			return e.encode(data, raw)
		case *BoxProposal:
			return e.encode(data, raw)
		case *Result:
			return e.encode(data, raw)
		case *FixedArray:
			return e.encode(data, raw)
		case *BoundedVec:
			return e.encode(data, raw)
		case *WeakBoundedVec:
			return e.encode(data, raw)
		case *BTreeSet:
			return e.encode(data, raw)
		case *OpaqueCall:
			return e.encodeOpaque("Call", data, raw)
		case *WrapperOpaque:
			return e.encodeOpaque(e.SubType, data, raw)
		}
	}
	return encoder.Encode(data)
}

// Read at most one compact u32. The original argument is optional and may
// be stale or truncated, so an invalid prefix simply supplies no hint.
func (raw originalHex) compact() (int, originalHex) {
	var header [5]byte
	n, err := hex.Decode(header[:], []byte(raw[:min(len(raw), 2*len(header))]))
	if err != nil || n == 0 || (header[0]&3 == 3 && header[0] != 3) {
		return 0, ""
	}
	var length CompactU32
	length.Data.Data = header[:]
	length.process(false)
	if length.CompactLength > n {
		return 0, ""
	}
	return length.Value.(int), raw[length.CompactLength*2:]
}
