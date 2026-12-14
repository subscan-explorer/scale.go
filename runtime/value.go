package runtime

import (
	"encoding/binary"
	"fmt"
)

const (
	maxDepth  = 128
	maxValues = 512 * 1024
)

// Value is an ordered SCALE value. Name is the field or extension name.
// Number holds booleans, unsigned values up to 64 bits, enum discriminants,
// option tags and BitVec bit counts. Bytes holds byte strings, packed bits,
// signed or wide integers (little endian), and opaque payloads. Large compacts
// use Bytes only when they exceed uint64. Children holds the fields of the
// selected variant, Some, struct, tuple or non-byte sequence, in wire order.
// Byte slices borrow the input. Keep it immutable until finished with the tree.
type Value struct {
	Name     string
	Number   uint64
	Bytes    []byte
	Children []Value
	typ      *plan
}

// TypeID returns the portable ID, or -1 for a caller-constructed value.
func (v Value) TypeID() int {
	if v.typ == nil {
		return -1
	}
	return v.typ.id
}

// Variant returns the selected enum or option name, or "" for other values.
func (v Value) Variant() string {
	if v.typ != nil && v.Number <= 255 {
		if variant := v.typ.underlying().variants[byte(v.Number)]; variant != nil {
			return variant.name
		}
	}
	return ""
}

// StorageType returns the portable ID of a pallet storage value, including
// the value (not the key) of a map. Use Decode and Append with this ID.
func (r *Runtime) StorageType(module, item string) (int, bool) {
	p, ok := r.storage[storageKey{module, item}]
	if !ok {
		return 0, false
	}
	return p.id, true
}

type decoder struct {
	cursor
	remaining int
}

func newDecoder(data []byte) decoder {
	return decoder{cursor: cursor{data: data}, remaining: maxValues}
}

func (d *decoder) allocate(n int) []Value {
	if n == 0 {
		return nil
	}
	if n < 0 || n > d.remaining {
		fail("SCALE value limit exceeded at offset %d", d.pos)
	}
	d.remaining -= n
	return make([]Value, n)
}

// Decode reads exactly one portable value. Malformed, truncated and trailing
// data return errors. Nested elements share a bounded allocation budget.
func (r *Runtime) Decode(typeID int, data []byte) (v Value, err error) {
	defer catch(&err)
	p := r.types[typeID]
	if p == nil {
		return Value{}, fmt.Errorf("unknown portable type %d", typeID)
	}
	d := newDecoder(data)
	value := d.read(p, 0)
	d.end()
	return value, nil
}

func (d *decoder) fields(fields []field, depth int) []Value {
	values := d.allocate(len(fields))
	for i, f := range fields {
		values[i] = d.read(f.typ, depth)
		values[i].Name = f.name
	}
	return values
}

func (p *plan) bitBytes(n uint64) int {
	if p.size == 0 || p.size > 8 || n > 1<<32-1 {
		fail("%w: invalid bit sequence", ErrUnsupported)
	}
	return int((n+uint64(p.size*8)-1)/uint64(p.size*8)) * p.size
}

func (d *decoder) read(typ *plan, depth int) Value {
	if depth >= maxDepth {
		fail("SCALE nesting limit at type %d", typ.id)
	}
	v := Value{typ: typ}
	p := typ.underlying()
	switch p.kind {
	case boolean, u8:
		v.Number = uint64(d.byte())
		if p.kind == boolean && v.Number > 1 {
			fail("invalid bool %d", v.Number)
		}
	case u16:
		v.Number = uint64(binary.LittleEndian.Uint16(d.take(2)))
	case u32, char:
		v.Number = uint64(binary.LittleEndian.Uint32(d.take(4)))
	case u64:
		v.Number = binary.LittleEndian.Uint64(d.take(8))
	case u128, u256:
		v.Bytes = d.take(1 << (p.kind - u8))
	case i8, i16, i32, i64, i128, i256:
		v.Bytes = d.take(1 << (p.kind - i8))
	case compact:
		if p.size == 0 {
			fail("%w: compact type %d", ErrUnsupported, p.id)
		}
		v.Number, v.Bytes = d.compact(p.size)
	case opaque, str:
		v.Bytes = d.bytes()
	case bitSequence:
		v.Number = uint64(d.length())
		v.Bytes = d.take(p.bitBytes(v.Number))
	case array, sequence:
		n := p.size
		if p.kind == sequence {
			n = d.length()
		}
		if p.plain {
			v.Bytes = d.take(n)
		} else {
			v.Children = d.allocate(n)
			for i := range v.Children {
				v.Children[i] = d.read(p.element, depth+1)
			}
		}
	case tuple, composite:
		v.Children = d.fields(p.fields, depth+1)
	case option, enumeration:
		index := d.byte()
		variant := p.variants[index]
		if variant == nil {
			fail("invalid variant %d for type %d at %d", index, p.id, d.pos-1)
		}
		v.Number = uint64(index)
		v.Children = d.fields(variant.fields, depth+1)
	default:
		fail("%w: type %d", ErrUnsupported, p.id)
	}
	return v
}

// Append validates and encodes a value directly after dst, without a
// hexadecimal intermediate. On error the original length is preserved.
func (r *Runtime) Append(dst []byte, typeID int, v Value) (out []byte, err error) {
	out = dst
	defer catch(&err)
	p := r.types[typeID]
	if p == nil {
		return dst, fmt.Errorf("unknown portable type %d", typeID)
	}
	return p.appendValue(dst, v, 0), nil
}

func appendFields(dst []byte, fields []field, values []Value, depth int) []byte {
	if len(values) != len(fields) {
		fail("expected %d fields, got %d", len(fields), len(values))
	}
	for i, f := range fields {
		dst = f.typ.appendValue(dst, values[i], depth)
	}
	return dst
}

func (typ *plan) appendValue(dst []byte, v Value, depth int) []byte {
	if depth >= maxDepth {
		fail("SCALE nesting limit at type %d", typ.id)
	}
	if v.typ != nil && v.typ != typ {
		fail("value does not belong to this runtime and type %d", typ.id)
	}
	p := typ.underlying()
	n := v.Number
	// Reject edits to the wrong representation instead of silently dropping
	// data (e.g. passing a byte string to a non-byte vector).
	if !p.validShape(v) {
		fail("unexpected value representation for type %d", typ.id)
	}
	switch p.kind {
	case boolean, u8, u16, u32, u64, char:
		switch p.kind {
		case boolean:
			if n <= 1 {
				return append(dst, byte(n))
			}
		case u8:
			if n < 1<<8 {
				return append(dst, byte(n))
			}
		case u16:
			if n < 1<<16 {
				return binary.LittleEndian.AppendUint16(dst, uint16(n))
			}
		case u32, char:
			if n < 1<<32 {
				return binary.LittleEndian.AppendUint32(dst, uint32(n))
			}
		case u64:
			return binary.LittleEndian.AppendUint64(dst, n)
		}
		fail("integer %d out of range for %s", n, p.name)
	case u128, u256, i8, i16, i32, i64, i128, i256:
		base := i8
		if p.kind < i8 {
			base = u8
		}
		width := 1 << (p.kind - base)
		if len(v.Bytes) != width {
			fail("expected %d bytes for %s", width, p.name)
		}
	case compact:
		if p.size == 0 || p.size < 8 && n>>(p.size*8) != 0 {
			fail("invalid compact for %s", p.name)
		}
		if len(v.Bytes) == 0 {
			return appendCompact(dst, n)
		}
		size := len(v.Bytes)
		if n != 0 || size <= 8 || size > p.size || v.Bytes[size-1] == 0 {
			fail("invalid wide compact")
		}
		dst = append(dst, byte((size-4)<<2|3))
	case str, opaque:
		dst = appendLength(dst, len(v.Bytes))
	case bitSequence:
		if len(v.Bytes) != p.bitBytes(n) {
			fail("bit count and storage length differ")
		}
		dst = appendLength(dst, int(n))
	case array, sequence:
		count := len(v.Children)
		if p.plain {
			count = len(v.Bytes)
		}
		if p.kind == sequence {
			dst = appendLength(dst, count)
		} else if count != p.size {
			fail("expected array length %d, got %d", p.size, count)
		}
		if !p.plain {
			for _, child := range v.Children {
				dst = p.element.appendValue(dst, child, depth+1)
			}
			return dst
		}
	case tuple, composite:
		return appendFields(dst, p.fields, v.Children, depth+1)
	case option, enumeration:
		variant := p.variants[byte(n)]
		if n > 255 || variant == nil {
			fail("invalid variant %d for type %d", n, p.id)
		}
		return appendFields(append(dst, byte(n)), variant.fields, v.Children, depth+1)
	default:
		fail("%w: type %d", ErrUnsupported, p.id)
	}
	return append(dst, v.Bytes...)
}

func (p *plan) validShape(v Value) bool {
	switch p.kind {
	case boolean, char, u8, u16, u32, u64:
		return len(v.Bytes) == 0 && len(v.Children) == 0
	case compact, bitSequence:
		return len(v.Children) == 0
	case enumeration, option:
		return len(v.Bytes) == 0
	case tuple, composite:
		return v.Number == 0 && len(v.Bytes) == 0
	case sequence, array:
		if !p.plain {
			return v.Number == 0 && len(v.Bytes) == 0
		}
	}
	return v.Number == 0 && len(v.Children) == 0
}
