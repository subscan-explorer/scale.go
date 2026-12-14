// Package runtime compiles portable SCALE metadata into an immutable codec.
// It does not read or change the global type registry. Keep the legacy codec
// for older metadata and chains with custom type or signed extension overrides.
package runtime

import (
	"encoding/binary"
	"strings"

	"github.com/itering/scale.go/types/convert"
)

type kind uint8

// The first 15 discriminants are scale-info's TypeDefPrimitive.
const (
	boolean kind = iota
	char
	str
	u8
	u16
	u32
	u64
	u128
	u256
	i8
	i16
	i32
	i64
	i128
	i256
	composite
	enumeration
	sequence
	array
	tuple
	compact
	bitSequence
	option
	opaque
)

var primitives = [...]string{"Bool", "Char", "Str", "U8", "U16", "U32", "U64", "U128", "U256", "I8", "I16", "I32", "I64", "I128", "I256"}

type field struct {
	name, typeName string
	typ            *plan
}

type variant struct {
	name   string
	fields []field
}

type plan struct {
	id             int
	kind           kind
	name           string
	element        *plan
	size           int
	fields         []field
	variants       map[byte]*variant
	plain, labeled bool
}

type record struct {
	module string
	*variant
}

type storageKey struct{ module, item string }

// Runtime belongs to a single metadata snapshot. It is safe to share between
// goroutines. Compiling another network or spec cannot change its behavior.
type Runtime struct {
	types             map[int]*plan
	calls, events     map[uint16]record
	storage           map[storageKey]*plan
	signer, signature *plan
	extensions        map[byte][]field
}

type compiler struct {
	cursor
	*Runtime
	version byte
	paths   map[string]int
	// V14 derives the signer and signature from UncheckedExtrinsic's parameters.
	params map[int]map[string]*plan
}

// Compile accepts raw V14–V16 metadata and the Option<OpaqueMetadata> RPC
// envelope. It retains only the wire layouts and names, never the input buffer.
func Compile(metadata []byte) (rt *Runtime, err error) {
	defer catch(&err)
	c := compiler{
		cursor: cursor{data: metadata},
		Runtime: &Runtime{
			calls:      make(map[uint16]record),
			events:     make(map[uint16]record),
			storage:    make(map[storageKey]*plan),
			extensions: make(map[byte][]field),
		},
		paths:  make(map[string]int),
		params: make(map[int]map[string]*plan),
	}
	if len(metadata) > 0 && metadata[0] == 1 {
		c.byte()
		inner := c.bytes()
		c.end()
		c.cursor = cursor{data: inner}
	}
	if string(c.take(4)) != "meta" {
		fail("invalid metadata magic")
	}
	c.version = c.byte()
	if c.version < 14 || c.version > 16 {
		fail("%w: metadata V%d", ErrUnsupported, c.version)
	}
	c.registry()
	count := len(c.types)
	for range c.count() {
		c.pallet()
	}
	c.extrinsic()
	if c.version < 16 {
		c.ref() // runtime type
	}
	if c.version >= 15 {
		c.apis()
	}
	c.end()
	if len(c.types) != count {
		fail("metadata refers to an unknown portable type")
	}
	return c.Runtime, nil
}

// Each entry in a metadata vector needs at least one byte. Check before
// allocating, including for truncated large compact counts.
func (c *compiler) count() int {
	n := c.length()
	if n > len(c.data)-c.pos {
		fail("invalid metadata count %d at %d", n, c.pos)
	}
	return n
}

func (c *compiler) text() string { return string(c.bytes()) }

func (c *compiler) optionalText() string {
	if c.flag() {
		return c.text()
	}
	return ""
}

func (c *compiler) docs() {
	for range c.count() {
		c.bytes()
	}
}

// Intern forward references before visiting their definitions. This handles
// sparse IDs and recursive types without recursively expanding their layouts.
func (c *compiler) ref() *plan {
	id := c.length()
	if p := c.types[id]; p != nil {
		return p
	}
	p := &plan{id: id}
	c.types[id] = p
	return p
}

func (c *compiler) fields() []field {
	fields := make([]field, c.count())
	for i := range fields {
		fields[i] = field{name: c.optionalText(), typ: c.ref(), typeName: convert.ConvertType(c.optionalText())}
		c.docs()
	}
	return fields
}

func (c *compiler) registry() {
	n := c.count()
	c.types = make(map[int]*plan, n)
	defined := make(map[int]bool, n)
	for range n {
		p := c.ref()
		if defined[p.id] {
			fail("duplicate portable type %d", p.id)
		}
		defined[p.id] = true
		path := make([]string, c.count())
		for i := range path {
			path[i] = c.text()
		}
		p.name = strings.Join(path, ":")
		for range c.count() {
			name := c.text()
			if c.flag() {
				arg := c.ref()
				if strings.HasSuffix(p.name, ":UncheckedExtrinsic") || strings.HasSuffix(p.name, ":WrapperOpaque") || strings.HasSuffix(p.name, ":WrapperKeepOpaque") {
					if c.params[p.id] == nil {
						c.params[p.id] = make(map[string]*plan)
					}
					c.params[p.id][name] = arg
				}
			}
		}
		switch tag := c.byte(); tag {
		case 0:
			p.kind, p.fields = composite, c.fields()
			c.paths[p.name]++
		case 1:
			p.kind, p.plain = enumeration, true
			p.variants = make(map[byte]*variant)
			for range c.count() {
				v := &variant{name: c.text(), fields: c.fields()}
				idx := c.byte()
				if p.variants[idx] != nil {
					fail("duplicate variant %d in type %d", idx, p.id)
				}
				p.variants[idx] = v
				p.plain = p.plain && len(v.fields) == 0
				c.docs()
			}
			if p.name == "Option" {
				p.kind = option
			}
			c.paths[p.name]++
		case 2:
			p.kind, p.element = sequence, c.ref()
		case 3:
			p.kind, p.size, p.element = array, int(binary.LittleEndian.Uint32(c.take(4))), c.ref()
		case 4:
			p.kind = tuple
			p.fields = make([]field, c.count())
			for i := range p.fields {
				p.fields[i].typ = c.ref()
			}
		case 5:
			p.kind = kind(c.byte())
			if int(p.kind) >= len(primitives) {
				fail("%w: primitive %d", ErrUnsupported, p.kind)
			}
			p.name = primitives[p.kind]
		case 6:
			p.kind, p.element = compact, c.ref()
		case 7:
			p.kind, p.element = bitSequence, c.ref()
			c.ref() // bit order does not affect the bytes stored on the wire
		default:
			fail("%w: portable type definition %d", ErrUnsupported, tag)
		}
		c.docs()
	}
	if len(c.types) != n {
		fail("unresolved portable type reference")
	}
	for _, p := range c.types {
		c.link(p)
	}
	for _, p := range c.types {
		c.finish(p)
	}
	// Collapse newtype chains after resolving their compatibility names.
	for _, p := range c.types {
		if p.kind == composite && p.element != nil {
			p.element = p.underlying()
		}
	}
}

func (c *compiler) deprecation() {
	if c.version < 16 {
		return
	}
	switch c.byte() {
	case 0, 1:
	case 2:
		c.bytes()
		c.optionalText()
	default:
		fail("invalid V16 deprecation")
	}
}

func (c *compiler) pallet() {
	module := c.text()
	if c.flag() {
		c.bytes() // storage prefix
		for range c.count() {
			name := c.text()
			c.flag()      // modifier
			if c.flag() { // Map: hashers and key type precede the value type
				c.bytes()
				c.ref()
			}
			c.storage[storageKey{module, name}] = c.ref()
			c.bytes()
			c.docs()
			c.deprecation()
		}
	}
	calls, events := c.palletEnum(), c.palletEnum()
	for range c.count() { // constants
		c.bytes()
		c.ref()
		c.bytes()
		c.docs()
		c.deprecation()
	}
	c.palletEnum() // errors
	if c.version >= 16 {
		for range c.count() { // associated types
			c.bytes()
			c.ref()
			c.docs()
		}
		for range c.count() { // view functions
			c.take(32)
			c.method()
		}
	}
	index := uint16(c.byte()) << 8
	addRecords(c.calls, module, index, calls)
	addRecords(c.events, module, index, events)
	if c.version >= 15 {
		c.docs()
	}
	c.deprecation()
}

func (c *compiler) palletEnum() *plan {
	if !c.flag() {
		return nil
	}
	p := c.ref()
	if p.kind != enumeration {
		fail("expected pallet enum, got type %d", p.id)
	}
	if c.version >= 16 {
		for range c.count() {
			c.byte()
			c.deprecation()
		}
	}
	return p
}

func addRecords(dst map[uint16]record, module string, index uint16, p *plan) {
	if p == nil {
		return
	}
	for id, v := range p.variants {
		key := index | uint16(id)
		if dst[key].variant != nil {
			fail("duplicate pallet lookup %04x", key)
		}
		dst[key] = record{module, v}
	}
}

func (c *compiler) extrinsic() {
	layouts := make(map[byte][]int)
	if c.version == 14 {
		params := c.params[c.ref().id]
		c.signer, c.signature = params["Address"], params["Signature"]
		c.byte()
	} else {
		if c.version == 15 {
			c.byte() // version
		} else {
			c.bytes() // versions
		}
		c.signer = c.ref()
		c.ref() // call
		c.signature = c.ref()
		if c.version == 15 {
			c.ref() // extra
		} else {
			for range c.count() {
				version := c.byte()
				if _, ok := layouts[version]; ok {
					fail("duplicate extension version %d", version)
				}
				ids := make([]int, c.count())
				for i := range ids {
					ids[i] = c.length()
				}
				layouts[version] = ids
			}
		}
	}
	catalog := make([]field, c.count())
	for i := range catalog {
		catalog[i] = field{name: c.text(), typ: c.ref()}
		c.ref() // additional signed / implicit
	}
	if c.version < 16 {
		c.extensions[0] = catalog
	}
	for version, ids := range layouts {
		fields := make([]field, len(ids))
		for i, id := range ids {
			if id >= len(catalog) {
				fail("invalid extension index %d", id)
			}
			fields[i] = catalog[id]
		}
		c.extensions[version] = fields
	}
}

func (c *compiler) method() {
	c.bytes()
	for range c.count() {
		c.bytes()
		c.ref()
	}
	c.ref()
	c.docs()
	c.deprecation()
}

func (c *compiler) apis() {
	for range c.count() {
		c.bytes()
		for range c.count() {
			c.method()
		}
		c.docs()
		if c.version >= 16 {
			c.length()
			c.deprecation()
		}
	}
	for range 3 { // outer enums
		c.ref()
	}
	for range c.count() { // custom values
		c.bytes()
		c.ref()
		c.bytes()
	}
}
