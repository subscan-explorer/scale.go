package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

// Only recover decoding/encoding errors raised by the cursor and plans.
// Programming errors (including bounds violations) must remain visible.
type wireError struct{ error }

func fail(format string, args ...any) {
	panic(wireError{fmt.Errorf(format, args...)})
}

func catch(err *error) {
	if v := recover(); v != nil {
		if e, ok := v.(wireError); ok {
			*err = e.error
			return
		}
		panic(v)
	}
}

type cursor struct {
	data []byte
	pos  int
}

func (c *cursor) take(n int) []byte {
	if n < 0 || n > len(c.data)-c.pos {
		fail("SCALE offset %d: need %d bytes, have %d", c.pos, n, len(c.data)-c.pos)
	}
	i := c.pos
	c.pos += n
	return c.data[i:c.pos:c.pos]
}

func (c *cursor) end() {
	if c.pos != len(c.data) {
		fail("SCALE offset %d: %d trailing bytes", c.pos, len(c.data)-c.pos)
	}
}

func (c *cursor) byte() byte { return c.take(1)[0] }

func (c *cursor) flag() bool {
	b := c.byte()
	if b > 1 {
		fail("invalid flag %d at offset %d", b, c.pos-1)
	}
	return b != 0
}

// Large integers stay in little-endian wire order, without a big.Int or
// decimal allocation. Small integers, including lengths, always fit in n.
func (c *cursor) compact(width int) (n uint64, large []byte) {
	head := c.byte()
	switch head & 3 {
	case 0:
		n = uint64(head >> 2)
	case 1:
		n = uint64(head>>2) | uint64(c.byte())<<6
		if n < 1<<6 {
			fail("non-canonical two-byte compact")
		}
	case 2:
		b := c.take(3)
		n = uint64(head>>2) | uint64(b[0])<<6 | uint64(b[1])<<14 | uint64(b[2])<<22
		if n < 1<<14 {
			fail("non-canonical four-byte compact")
		}
	case 3:
		size := int(head>>2) + 4
		if size > width {
			fail("compact exceeds %d bytes", width)
		}
		b := c.take(size)
		if b[size-1] == 0 || (size == 4 && b[3] < 64) {
			fail("non-canonical large compact")
		}
		if size > 8 {
			return 0, b
		}
		for i := size - 1; i >= 0; i-- {
			n = n<<8 | uint64(b[i])
		}
	}
	if width < 8 && n>>(width*8) != 0 {
		fail("compact exceeds %d bytes", width)
	}
	return n, nil
}

func (c *cursor) length() int {
	n, _ := c.compact(4)
	if int(n) < 0 {
		fail("length overflows int")
	}
	return int(n)
}

func (c *cursor) bytes() []byte { return c.take(c.length()) }

func appendCompact(dst []byte, n uint64) []byte {
	switch {
	case n < 1<<6:
		return append(dst, byte(n<<2))
	case n < 1<<14:
		return binary.LittleEndian.AppendUint16(dst, uint16(n<<2|1))
	case n < 1<<30:
		return binary.LittleEndian.AppendUint32(dst, uint32(n<<2|2))
	}
	size := (bits.Len64(n) + 7) / 8
	dst = append(dst, byte((size-4)<<2|3))
	for range size {
		dst = append(dst, byte(n))
		n >>= 8
	}
	return dst
}

func appendLength(dst []byte, n int) []byte {
	if uint64(n) > 1<<32-1 {
		fail("length exceeds u32")
	}
	return appendCompact(dst, uint64(n))
}

// ErrUnsupported indicates a layout requiring the original, registry-based codec.
var ErrUnsupported = errors.New("unsupported runtime layout")
