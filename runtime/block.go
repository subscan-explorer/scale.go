package runtime

import (
	"encoding/binary"
	"slices"

	"golang.org/x/crypto/blake2b"
)

// Record is a call or event. Index is the pallet byte followed by the
// variant byte, e.g. 0x0503. Module and Name are descriptive labels.
type Record struct {
	Index        uint16
	Module, Name string
	Fields       []Value
	raw          []byte
}

// Extrinsic holds a V4 or V5 transaction. Version includes the preamble
// flags (04, 84, 05, 45 or 85 in hex). Hash is computed for signed and
// general transactions. Fields are encoded in metadata order.
type Extrinsic struct {
	Version, ExtensionVersion byte
	Signer, Signature         Value
	Extensions                []Value
	Call                      Record
	Hash                      [32]byte
	length                    int
}

// Event represents one System.Events entry, in block order.
type Event struct {
	Phase          byte
	ExtrinsicIndex uint32
	Record
	Topics [][32]byte
}

func (d *decoder) record(table map[uint16]record) Record {
	index := binary.BigEndian.Uint16(d.take(2))
	def, ok := table[index]
	if !ok {
		fail("unknown pallet lookup %04x", index)
	}
	start := d.pos
	values := d.fields(def.fields, 0)
	return Record{Index: index, Module: def.module, Name: def.name, Fields: values, raw: d.data[start:d.pos:d.pos]}
}

func appendRecord(dst []byte, table map[uint16]record, rec Record) []byte {
	def, ok := table[rec.Index]
	if !ok {
		fail("unknown pallet lookup %04x", rec.Index)
	}
	return appendFields(binary.BigEndian.AppendUint16(dst, rec.Index), def.fields, rec.Fields, 0)
}

func (r *Runtime) layout(version byte) []field {
	fields, ok := r.extensions[version]
	if !ok {
		fail("%w: transaction extension version %d", ErrUnsupported, version)
	}
	return fields
}

func (r *Runtime) signed() {
	if r.signer == nil || r.signature == nil {
		fail("%w: missing address or signature type", ErrUnsupported)
	}
}

// DecodeExtrinsic requires a canonical compact length prefix and consumes
// the entire transaction. Byte fields borrow data, as for Decode.
func (r *Runtime) DecodeExtrinsic(data []byte) (result *Extrinsic, err error) {
	defer catch(&err)
	d := newDecoder(data)
	length := d.length()
	if length != len(data)-d.pos {
		fail("extrinsic length %d, have %d", length, len(data)-d.pos)
	}
	tx := &Extrinsic{Version: d.byte(), length: length}
	switch tx.Version {
	case 0x04, 0x05:
	case 0x84, 0x85:
		r.signed()
		tx.Signer = d.read(r.signer, 0)
		tx.Signature = d.read(r.signature, 0)
		if tx.Version == 0x85 {
			tx.ExtensionVersion = d.byte()
		}
		tx.Extensions = d.fields(r.layout(tx.ExtensionVersion), 0)
	case 0x45:
		tx.ExtensionVersion = d.byte()
		tx.Extensions = d.fields(r.layout(tx.ExtensionVersion), 0)
	default:
		fail("%w: extrinsic preamble %#x", ErrUnsupported, tx.Version)
	}
	tx.Call = d.record(r.calls)
	d.end()
	if tx.Version&0xc0 != 0 {
		tx.Hash = blake2b.Sum256(data)
	}
	return tx, nil
}

// AppendExtrinsic writes the current fields, including a freshly computed
// length. It never copies a cached transaction or parameter payload.
func (r *Runtime) AppendExtrinsic(dst []byte, tx *Extrinsic) (out []byte, err error) {
	out = dst
	defer catch(&err)
	if tx == nil {
		fail("missing extrinsic")
	}
	start := len(dst)
	// Reserve the likely prefix width. Only shift the body if an edit
	// crossed a compact length boundary.
	dst = slices.Grow(dst, tx.length+5)
	dst = appendLength(dst, tx.length)
	body := len(dst)
	dst = append(dst, tx.Version)
	switch tx.Version {
	case 0x04, 0x05:
		if len(tx.Extensions) != 0 || tx.ExtensionVersion != 0 {
			fail("unexpected extensions on bare extrinsic")
		}
	case 0x84, 0x85:
		r.signed()
		dst = r.signer.appendValue(dst, tx.Signer, 0)
		dst = r.signature.appendValue(dst, tx.Signature, 0)
		if tx.Version == 0x85 {
			dst = append(dst, tx.ExtensionVersion)
		} else if tx.ExtensionVersion != 0 {
			fail("unexpected V4 extension version")
		}
		dst = appendFields(dst, r.layout(tx.ExtensionVersion), tx.Extensions, 0)
	case 0x45:
		dst = append(dst, tx.ExtensionVersion)
		dst = appendFields(dst, r.layout(tx.ExtensionVersion), tx.Extensions, 0)
	default:
		fail("%w: extrinsic preamble %#x", ErrUnsupported, tx.Version)
	}
	dst = appendRecord(dst, r.calls, tx.Call)
	size := len(dst) - body
	if size != tx.length {
		var buf [5]byte
		prefix := appendLength(buf[:0], size)
		offset := start + len(prefix)
		if offset > body {
			dst = slices.Grow(dst, offset-body)
			dst = dst[:offset+size]
		}
		copy(dst[offset:], dst[body:body+size])
		copy(dst[start:], prefix)
		dst = dst[:offset+size]
	}
	return dst, nil
}

// DecodeEvents decodes the complete SCALE vector from System.Events.
func (r *Runtime) DecodeEvents(data []byte) (result []Event, err error) {
	defer catch(&err)
	d := newDecoder(data)
	count := d.length()
	if count > maxValues || count > (len(data)-d.pos)/4 {
		fail("invalid event count %d", count)
	}
	events := make([]Event, count)
	for i := range events {
		e := &events[i]
		e.Phase = d.byte()
		if e.Phase > 2 {
			fail("invalid phase %d", e.Phase)
		}
		if e.Phase == 0 {
			e.ExtrinsicIndex = binary.LittleEndian.Uint32(d.take(4))
		}
		e.Record = d.record(r.events)
		n := d.length()
		if n > (len(data)-d.pos)/32 {
			fail("truncated topics")
		}
		e.Topics = make([][32]byte, n)
		for j := range e.Topics {
			copy(e.Topics[j][:], d.take(32))
		}
	}
	d.end()
	return events, nil
}

// AppendEvents writes a complete System.Events vector after dst.
func (r *Runtime) AppendEvents(dst []byte, events []Event) (out []byte, err error) {
	out = dst
	defer catch(&err)
	dst = appendLength(dst, len(events))
	for i := range events {
		e := &events[i]
		if e.Phase > 2 {
			fail("invalid phase %d", e.Phase)
		}
		dst = append(dst, e.Phase)
		if e.Phase == 0 {
			dst = binary.LittleEndian.AppendUint32(dst, e.ExtrinsicIndex)
		}
		dst = appendRecord(dst, r.events, e.Record)
		dst = appendLength(dst, len(e.Topics))
		for j := range e.Topics {
			dst = append(dst, e.Topics[j][:]...)
		}
	}
	return dst, nil
}
