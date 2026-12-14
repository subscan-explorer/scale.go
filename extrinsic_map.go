package scalecodec

import (
	"math"
	"unicode/utf8"

	"github.com/itering/scale.go/types"
	"github.com/shopspring/decimal"
)

// ToMap historically returns the result of a JSON round trip, including
// float64 numbers, nil slices as untyped nil, and independent maps. Keep the
// original round trip for user-defined marshalers and uncommon values.
func (g *GenericExtrinsic) projectMap() (map[string]any, bool) {
	if g == nil {
		return nil, true
	}
	if decimal.MarshalJSONWithoutQuotes {
		return nil, false
	}
	for _, s := range [...]string{g.VersionInfo, g.AddressType, g.Signature, g.Era, g.ExtrinsicHash, g.CallModuleFunction, g.CallCode, g.CallModule, g.ParamsRaw} {
		if !utf8.ValidString(s) {
			return nil, false
		}
	}
	var params any
	if g.Params != nil {
		items := make([]any, len(g.Params))
		for i, p := range g.Params {
			value, ok := projectValue(p.Value, 0)
			if !ok || !utf8.ValidString(p.Name) || !utf8.ValidString(p.Type) || !utf8.ValidString(p.TypeName) {
				return nil, false
			}
			items[i] = map[string]any{"name": p.Name, "type": p.Type, "type_name": p.TypeName, "value": value}
		}
		params = items
	}
	m := map[string]any{
		"version_info": g.VersionInfo, "extrinsic_length": float64(g.ExtrinsicLength), "address_type": g.AddressType,
		"tip": g.Tip.String(), "signature": g.Signature, "nonce": float64(g.Nonce), "era": g.Era,
		"extrinsic_hash": g.ExtrinsicHash, "call_module_function": g.CallModuleFunction,
		"call_code": g.CallCode, "call_module": g.CallModule, "params": params, "params_raw": g.ParamsRaw,
		"transaction_extension_version": float64(g.TransactionExtensionVersion),
	}
	for _, field := range [...]struct {
		name  string
		value any
	}{
		{"signed_extensions", g.SignedExtensions}, {"account_id", g.AccountId}, {"signer", g.Signer}, {"signature_raw", g.SignatureRaw},
	} {
		value, ok := projectValue(field.value, 0)
		if !ok {
			return nil, false
		}
		m[field.name] = value
	}
	return m, true
}

func projectValue(value any, depth int) (any, bool) {
	if depth >= 128 { // includes cyclic caller-supplied values
		return nil, false
	}
	switch v := value.(type) {
	case nil, bool:
		return value, true
	case string:
		return v, utf8.ValidString(v)
	case int:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case int64:
		return float64(v), true
	case float64:
		return v, !math.IsNaN(v) && !math.IsInf(v, 0)
	case decimal.Decimal:
		return v.String(), true
	case map[string]any:
		if v == nil {
			return nil, true
		}
		m := make(map[string]any, len(v))
		for key, item := range v {
			x, ok := projectValue(item, depth+1)
			if !ok || !utf8.ValidString(key) {
				return nil, false
			}
			m[key] = x
		}
		return m, true
	case []any:
		if v == nil {
			return nil, true
		}
		items := make([]any, len(v))
		for i, item := range v {
			x, ok := projectValue(item, depth+1)
			if !ok {
				return nil, false
			}
			items[i] = x
		}
		return items, true
	case []types.ExtrinsicParam:
		if v == nil {
			return nil, true
		}
		items := make([]any, len(v))
		for i, p := range v {
			x, ok := projectValue(p.Value, depth+1)
			if !ok || !utf8.ValidString(p.Name) || !utf8.ValidString(p.Type) {
				return nil, false
			}
			items[i] = map[string]any{"name": p.Name, "type": p.Type, "value": x}
		}
		return items, true
	}
	return nil, false
}
