package runtime

import (
	"strconv"
	"strings"
)

// Link aliases once. Recursive variants and containers keep pointers to
// their children. Names are compatibility labels, never dispatch keys.
func (c *compiler) link(p *plan) {
	if p.kind == option {
		none, some := p.variants[0], p.variants[1]
		if none == nil || len(none.fields) != 0 || some == nil || len(some.fields) != 1 || len(p.variants) != 2 {
			fail("invalid option type %d", p.id)
		}
		p.element = some.fields[0].typ
	}
	if p.kind == composite {
		if strings.HasSuffix(p.name, ":WrapperOpaque") || strings.HasSuffix(p.name, ":WrapperKeepOpaque") {
			params := c.params[p.id]
			if len(params) != 1 {
				fail("%w: opaque wrapper %d", ErrUnsupported, p.id)
			}
			for _, t := range params {
				p.element = t
			}
			p.kind = opaque
		} else if len(p.fields) == 1 {
			p.element = p.fields[0].typ
		}
	}
}

func (p *plan) underlying() *plan {
	for depth := 0; p.kind == composite && p.element != nil; depth++ {
		if depth >= maxDepth {
			fail("recursive newtype %d", p.id)
		}
		p = p.element
	}
	return p
}

func (c *compiler) finish(p *plan) {
	switch p.kind {
	case compact, bitSequence:
		el := p.element.underlying()
		if el.kind >= u8 && el.kind <= u256 {
			p.size = 1 << (el.kind - u8)
		}
	case array, sequence:
		if p.element.underlying().kind == u8 {
			p.plain = true
		}
	}
	p.name = c.label(p, 0)
}

// Names are only needed for projecting typed results into legacy maps.
// Stop at named aggregates so recursive types (e.g. Vec<Call>) stay finite.
func (c *compiler) label(p *plan, depth int) string {
	if depth >= maxDepth {
		fail("recursive type label %d", p.id)
	}
	if p.labeled {
		return p.name
	}
	p.labeled = true
	name := p.name
	switch p.kind {
	case composite, enumeration:
		last := name[strings.LastIndex(name, ":")+1:]
		switch {
		case strings.HasPrefix(name, "primitive_types:"):
			name = last
		case last == "AccountId32":
			name = "AccountId"
		case last == "AccountId20":
			name = "H160"
		case p.kind == enumeration && (last == "Call" || last == "RuntimeCall" || last == "Event"):
			name = "Call"
		case name == "Result" && len(p.variants) == 2:
			a, b := p.variants[0], p.variants[1]
			if a == nil || b == nil || len(a.fields) != 1 || len(b.fields) != 1 {
				fail("invalid Result layout")
			}
			name = "Result<" + c.label(a.fields[0].typ, depth+1) + "," + c.label(b.fields[0].typ, depth+1) + ">"
		case p.kind == composite && p.element != nil:
			name = c.label(p.element, depth+1)
		case c.paths[name] > 1:
			name += "@" + strconv.Itoa(p.id)
		}
	case tuple:
		if len(p.fields) == 0 {
			name = "NULL"
			break
		}
		var b strings.Builder
		b.WriteString("Tuple:")
		for _, f := range p.fields {
			b.WriteString(c.label(f.typ, depth+1))
			if b.Len() > 1<<16 {
				fail("tuple label too large")
			}
		}
		name = b.String()
	case array:
		name = "NULL"
		if p.size != 0 {
			name = "[" + c.label(p.element, depth+1) + "; " + strconv.Itoa(p.size) + "]"
		}
	case sequence, compact, option, opaque:
		prefix := [...]string{sequence: "Vec", compact: "compact", option: "option", opaque: "WrapperOpaque"}[p.kind]
		name = prefix + "<" + c.label(p.element, depth+1) + ">"
	case bitSequence:
		name = "BitVec"
	}
	if len(name) > 1<<16 {
		fail("type label too large")
	}
	p.name = name
	return name
}
