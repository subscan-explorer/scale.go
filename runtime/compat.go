package runtime

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	scale "github.com/itering/scale.go"
	"github.com/itering/scale.go/types"
	"github.com/itering/scale.go/utiles"
	"github.com/shopspring/decimal"
)

// The adapters below project typed results into the original Go shapes.
// Dispatch and encoding never consult a global name or registry.
func littleInt(b []byte) *big.Int {
	data := slices.Clone(b)
	slices.Reverse(data)
	return new(big.Int).SetBytes(data)
}

func byteString(b []byte) string {
	if utiles.IsASCII(b) {
		return string(b)
	}
	return "0x" + hex.EncodeToString(b)
}

// Opaque envelopes start a separate SCALE stream. Limit their nesting
// independently of the depth limit inside each decoded value.
type projection struct {
	*Runtime
	opaqueDepth int
}

func (r projection) object(values []Value, base int) map[string]any {
	m := make(map[string]any, len(values))
	for i, v := range values {
		name := v.Name
		if name == "" {
			name = "col" + strconv.Itoa(i+base)
		}
		m[name] = r.legacy(v)
	}
	return m
}

func (r projection) legacy(v Value) any {
	p := v.typ.underlying()
	switch v.typ.name {
	case "AccountId", "H160", "H256", "H512":
		return "0x" + hex.EncodeToString(v.Bytes)
	case "Call":
		if len(v.Children) == 1 && v.Children[0].typ.underlying().kind == enumeration {
			inner := v.Children[0]
			index := uint16(v.Number<<8 | inner.Number)
			if rec, ok := r.calls[index]; ok {
				var params []types.ExtrinsicParam
				for _, value := range inner.Children {
					params = append(params, types.ExtrinsicParam{Name: value.Name, Type: value.typ.name, Value: r.legacy(value)})
				}
				return map[string]any{"call_index": fmt.Sprintf("%04x", index), "call_module": rec.module, "call_name": rec.name, "params": params}
			}
		}
	}
	switch p.kind {
	case boolean:
		return v.Number != 0
	case char:
		return string(rune(v.Number))
	case u8:
		return int(v.Number)
	case u16:
		return uint16(v.Number)
	case u32:
		return uint32(v.Number)
	case u64:
		return v.Number
	case u128:
		return littleInt(v.Bytes).String()
	case u256:
		return decimal.NewFromBigInt(littleInt(v.Bytes), 0)
	case i8, i16, i32, i64, i128, i256:
		n := littleInt(v.Bytes)
		if v.Bytes[len(v.Bytes)-1]&128 != 0 {
			n.Sub(n, new(big.Int).Lsh(big.NewInt(1), uint(len(v.Bytes)*8)))
		}
		return n
	case compact:
		switch p.size {
		case 4:
			return int(v.Number)
		case 16, 32:
			n := new(big.Int).SetUint64(v.Number)
			if len(v.Bytes) > 0 {
				n = littleInt(v.Bytes)
			}
			return decimal.NewFromBigInt(n, 0)
		}
		return v.Number
	case bitSequence:
		var buf strings.Builder
		buf.Grow(2 + len(v.Bytes)*9)
		buf.WriteString("0b")
		for i, b := range v.Bytes {
			if i > 0 {
				buf.WriteByte('_')
			}
			for k := 7; k >= 0; k-- {
				buf.WriteByte('0' + (b >> k & 1))
			}
		}
		return buf.String()
	case str:
		return byteString(v.Bytes)
	case opaque:
		r.opaqueDepth++
		if r.opaqueDepth > maxDepth {
			fail("opaque nesting limit")
		}
		if inner, err := r.Decode(p.element.id, v.Bytes); err == nil {
			return r.legacy(inner)
		}
		return "0x" + hex.EncodeToString(v.Bytes)
	case array, sequence:
		if p.kind == array && p.size == 0 {
			return nil
		}
		if p.plain {
			return byteString(v.Bytes)
		}
		var items []any
		if len(v.Children) > 0 {
			items = make([]any, len(v.Children))
			for i, child := range v.Children {
				items[i] = r.legacy(child)
			}
		}
		return items
	case tuple, composite:
		if p.kind == tuple && len(v.Children) == 0 {
			return nil
		}
		return r.object(v.Children, 1)
	case option:
		if v.Number == 0 {
			return nil
		}
		return r.legacy(v.Children[0])
	case enumeration:
		name := v.Variant()
		if name == "Err" && strings.HasPrefix(p.name, "Result<") {
			name = "Error"
		}
		if p.plain {
			return name
		}
		var payload any
		switch len(v.Children) {
		case 0:
			payload = "NULL"
		case 1:
			payload = r.legacy(v.Children[0])
		default:
			payload = r.object(v.Children, 0)
		}
		return map[string]any{name: payload}
	}
	fail("%w: projection for type %d", ErrUnsupported, p.id)
	return nil
}

func unwrap(v any) (string, any) {
	if m, ok := v.(map[string]any); ok {
		for name, child := range m {
			return name, child
		}
	}
	return "AccountId", v
}

// DecodeGenericExtrinsic decodes a length-prefixed transaction into the
// original GenericExtrinsic representation, including ParamsRaw.
func (r *Runtime) DecodeGenericExtrinsic(data []byte) (result *scale.GenericExtrinsic, err error) {
	defer catch(&err)
	tx, err := r.DecodeExtrinsic(data)
	if err != nil {
		return nil, err
	}
	project := projection{Runtime: r}
	call := tx.Call
	g := &scale.GenericExtrinsic{
		VersionInfo:                 hex.EncodeToString([]byte{tx.Version}),
		ExtrinsicLength:             tx.length,
		TransactionExtensionVersion: int(tx.ExtensionVersion),
		CallCode:                    fmt.Sprintf("%04x", call.Index),
		CallModule:                  call.Module,
		CallModuleFunction:          call.Name,
		ParamsRaw:                   hex.EncodeToString(call.raw),
		Params:                      make([]scale.ExtrinsicParam, len(call.Fields)),
	}
	for i, f := range r.calls[call.Index].fields {
		g.Params[i] = scale.ExtrinsicParam{Name: f.name, Type: f.typ.name, TypeName: f.typeName, Value: project.legacy(call.Fields[i])}
	}
	if tx.Version&0xc0 == 0 {
		return g, nil
	}
	g.ExtrinsicHash = "0x" + hex.EncodeToString(tx.Hash[:])
	general := tx.Version == 0x45
	if !general {
		g.Signer = project.legacy(tx.Signer)
		g.AddressType, g.AccountId = unwrap(g.Signer)
		g.SignatureRaw = project.legacy(tx.Signature)
		_, sig := unwrap(g.SignatureRaw)
		g.Signature, _ = sig.(string)
	}
	g.SignedExtensions = make(map[string]any)
	for _, ext := range tx.Extensions {
		value := project.legacy(ext)
		if general {
			g.SignedExtensions[ext.Name] = value
		} else if value != nil && ext.Name != "CheckMortality" && ext.Name != "CheckNonce" && ext.Name != "ChargeTransactionPayment" {
			if m, ok := value.(map[string]any); !ok || len(m) > 0 {
				g.SignedExtensions[ext.Name] = value
			}
		}
		switch ext.Name {
		case "CheckMortality":
			g.Era = hex.EncodeToString(ext.typ.appendValue(nil, ext, 0))
		case "CheckNonce":
			g.Nonce = int(ext.Number)
		case "ChargeTransactionPayment", "ChargeAssetTxPayment":
			if obj, ok := value.(map[string]any); ok {
				value = obj["tip"]
			}
			g.Tip = utiles.DecimalFromInterface(value)
		case "VerifyMultiSignature":
			m, _ := value.(map[string]any)
			if signed, ok := m["Signed"].(map[string]any); ok {
				g.AccountId = signed["account"]
				g.Signer = g.AccountId
				g.AddressType = "AccountId"
				g.SignatureRaw = signed["signature"]
				_, sig := unwrap(g.SignatureRaw)
				g.Signature, _ = sig.(string)
			}
		}
	}
	return g, nil
}

// DecodeEventMaps uses the same keys and Go value types as EventsDecoder.
func (r *Runtime) DecodeEventMaps(data []byte) (result []any, err error) {
	defer catch(&err)
	events, err := r.DecodeEvents(data)
	if err != nil || len(events) == 0 {
		return nil, err
	}
	project := projection{Runtime: r}
	maps := make([]any, len(events))
	for i, e := range events {
		params := make([]scale.EventParam, len(e.Fields))
		for j, f := range r.events[e.Index].fields {
			params[j] = scale.EventParam{Name: f.name, Type: f.typ.name, TypeName: f.typeName, Value: project.legacy(e.Fields[j])}
		}
		topics := make([]string, len(e.Topics))
		for j := range topics {
			topics[j] = "0x" + hex.EncodeToString(e.Topics[j][:])
		}
		maps[i] = map[string]any{
			"phase": int(e.Phase), "extrinsic_idx": int(e.ExtrinsicIndex),
			"type": fmt.Sprintf("%04x", e.Index), "module_id": e.Module, "event_id": e.Name,
			"params": params, "topic": topics, "params_raw": hex.EncodeToString(e.raw), "event_idx": i,
		}
	}
	return maps, nil
}
