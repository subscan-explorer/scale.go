package types

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/huandu/xstrings"
	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/itering/scale.go/utiles/crypto/ethereum"
	"github.com/itering/scale.go/utiles/uint128"
	"github.com/shopspring/decimal"
)

type H160 struct{ ScaleDecoder }

type Other struct{ HexBytes }

type ChangesTrieRoot struct{ HexBytes }

type BTreeSet struct{ Vec }

type RuntimeEnvironmentUpdated struct{ Null }

type SlotNumber struct{ U64 }

type Null struct{ ScaleDecoder }

func (*Null) TypeStructString() string {
	return "NULL"
}

type Empty struct{ ScaleDecoder }

func (e *Empty) Process() {
	e.Value = "NULL"
}

func (e *Empty) Encode(interface{}) string { return "" }

func (h *H160) Process() {
	h.Value = utiles.AddHex(utiles.BytesToHex(h.NextBytes(20)))
}

func (h *H160) Encode(value interface{}) string {
	valueStr, ok := value.(string)
	if !ok {
		panic("invalid H160 input")
	}
	return utiles.AddHex(strings.ToLower(valueStr))
}

func (h *H160) TypeStructString() string {
	return "H160"
}

type H256 struct {
	ScaleDecoder
}

func (h *H256) Process() {
	h.Value = utiles.AddHex(utiles.BytesToHex(h.NextBytes(32)))
}

func (h *H256) Encode(value interface{}) string {
	valueStr, ok := value.(string)
	if !ok {
		panic("invalid H256 input")
	}
	return utiles.AddHex(strings.ToLower(valueStr))
}

func (h *H256) TypeStructString() string {
	return "H256"
}

type H512 struct {
	ScaleDecoder
}

func (h *H512) Process() {
	h.Value = utiles.AddHex(utiles.BytesToHex(h.NextBytes(64)))
}

func (h *H512) Encode(value interface{}) string {
	valueStr, ok := value.(string)
	if !ok {
		panic("invalid H512 input")
	}
	return utiles.AddHex(strings.ToLower(valueStr))
}

func (h *H512) TypeStructString() string {
	return "H512"
}

type Era struct {
	ScaleDecoder
}

func (e *Era) Process() {
	optionHex := utiles.BytesToHex(e.NextBytes(1))
	if optionHex == "00" {
		e.Value = optionHex
	} else {
		e.Value = optionHex + utiles.BytesToHex(e.NextBytes(1))
	}
}

func (e *Era) Encode(value interface{}) string {
	era, ok := value.(string)
	if !ok {
		panic("invalid Era input")
	}
	return era
}

type EraExtrinsic struct{ Era }

type CompactMoment struct {
	CompactU32
}

func (m *CompactMoment) Process() {
	m.CompactU32.Process()
	if m.Value.(int) > 10000000000 {
		m.Value = m.Value.(int) / 1000
	}
}

type Moment struct {
	U64
}

func (m *Moment) Process() {
	m.U64.Process()
	if m.Value.(uint64) > 10000000000 {
		m.Value = m.Value.(uint64) / 1000
	}
}

type BlockNumber struct {
	U32
}

type Address struct {
	ScaleDecoder
	AccountLength string `json:"account_length"`
}

func (a *Address) Process() {
	AccountLength := a.NextBytes(1)
	a.AccountLength = utiles.BytesToHex(AccountLength)
	if a.AccountLength == "ff" {
		a.Value = utiles.BytesToHex(a.NextBytes(32))
		return
	}
	a.Value = utiles.BytesToHex(append(AccountLength, a.NextBytes(31)...))
}

type GenericAddress struct {
	ScaleDecoder
	AccountLength string `json:"account_length"`
}

func (a *GenericAddress) Process() {
	AccountLength := a.NextBytes(1)
	a.AccountLength = utiles.BytesToHex(AccountLength)
	if a.AccountLength == "ff" {
		a.Value = utiles.BytesToHex(a.NextBytes(32))
		return
	}
	switch a.AccountLength {
	case "fc":
		a.NextBytes(2)
	case "fd":
		a.NextBytes(4)
	case "fe":
		a.NextBytes(8)
	default:
		a.Value = utiles.BytesToHex(append(AccountLength, a.NextBytes(31)...))
	}
}

type Signature struct {
	H512
}

type AccountId struct {
	ScaleDecoder
}

func (s *AccountId) Process() {
	s.Value = utiles.AddHex(xstrings.RightJustify(utiles.BytesToHex(s.NextBytes(32)), 64, "0"))
}

func (s *AccountId) Encode(value interface{}) string {
	valueStr, ok := value.(string)
	if !ok {
		panic("invalid AccountId input")
	}
	return valueStr
}

func (s *AccountId) TypeStructString() string {
	return "AccountId"
}

type Balance struct {
	U128
}

func (b *Balance) Process() {
	data := b.NextBytes(16)
	var c [16]byte
	copy(c[:], data)
	if utiles.BytesToHex(c[:]) == "ffffffffffffffffffffffffffffffff" {
		b.Value = decimal.NewFromInt32(-1)
		return
	}
	b.Value = decimal.NewFromBigInt(uint128.FromBytes(c[:]).Big(), 0)
}

type LogDigest struct{ Enum }

func (l *LogDigest) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	l.ValueList = []string{"Other", "AuthoritiesChange", "ChangesTrieRoot", "SealV0", "Consensus", "Seal", "PreRuntime", "ChangesTrieSignal", "RuntimeEnvironmentUpdated"}
	l.Enum.Init(data, option)
}

func (l *LogDigest) Process() {
	l.Index = l.GetNextU8()
	indexType := l.ValueList[l.Index]
	if indexType == "" {
		panic(fmt.Sprintf("LogDigest index %d not in list", l.Index))
	}
	l.Value = map[string]interface{}{
		"type":  indexType,
		"value": l.ProcessAndUpdateData(indexType),
	}
}

type AuthoritiesChange struct{ Vec }

func (l *AuthoritiesChange) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	option.SubType = "AccountId"
	l.Vec.Init(data, option)
}

type SealV0 struct{ Struct }

func (s *SealV0) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	s.Struct.TypeMapping = &TypeMapping{Names: []string{"slot", "signature"}, Types: []string{"u64", "Signature"}}
	s.Struct.Init(data, option)
}

type Consensus struct{ Struct }

func (s *Consensus) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	s.Struct.TypeMapping = &TypeMapping{Names: []string{"engine", "data"}, Types: []string{"u32", "Vec<u8>"}}
	s.Struct.Init(data, option)
}

type Seal struct{ Struct }

func (s *Seal) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	s.Struct.TypeMapping = &TypeMapping{Names: []string{"engine", "data"}, Types: []string{"u32", "HexBytes"}}
	s.Struct.Init(data, option)
}

type PreRuntime struct{ Struct }

func (s *PreRuntime) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	s.Struct.TypeMapping = &TypeMapping{Names: []string{"engine", "data"}, Types: []string{"u32", "HexBytes"}}
	s.Struct.Init(data, option)
}

type Exposure struct{ Struct }

func (s *Exposure) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	s.Struct.TypeMapping = &TypeMapping{Names: []string{"total", "own", "others"}, Types: []string{"Compact<Balance>", "Compact<Balance>", "Vec<IndividualExposure<AccountId, Balance>>"}}
	s.Struct.Init(data, option)
}

type IndividualExposure struct{ Struct }

func (s *IndividualExposure) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	s.Struct.TypeMapping = &TypeMapping{Names: []string{"who", "value"}, Types: []string{"AccountId", "Compact<Balance>"}}
	s.Struct.Init(data, option)
}

type RawAuraPreDigest struct{ Struct }

func (s *RawAuraPreDigest) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	s.Struct.TypeMapping = &TypeMapping{Names: []string{"slotNumber"}, Types: []string{"u64"}}
	s.Struct.Init(data, option)
}

type RawBabePreDigestPrimary struct{ Struct }

func (r *RawBabePreDigestPrimary) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	r.Struct.TypeMapping = &TypeMapping{
		Names: []string{"authorityIndex", "slotNumber", "weight", "vrfOutput", "vrfProof"},
		Types: []string{"u32", "SlotNumber", "BabeBlockWeight", "H256", "H256"},
	}
	r.Struct.Init(data, option)
}

type RawBabePreDigestSecondary struct{ Struct }

func (r *RawBabePreDigestSecondary) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	r.Struct.TypeMapping = &TypeMapping{Names: []string{"authorityIndex", "slotNumber", "weight"}, Types: []string{"u32", "SlotNumber", "BabeBlockWeight"}}
	r.Struct.Init(data, option)
}

type RawBabePreDigestSecondaryVRF struct{ Struct }

func (r *RawBabePreDigestSecondaryVRF) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	r.Struct.TypeMapping = &TypeMapping{Names: []string{"authorityIndex", "slotNumber", "vrfOutput", "vrfProof"}, Types: []string{"u32", "SlotNumber", "VrfData", "VrfProof"}}
	r.Struct.Init(data, option)
}

type LockIdentifier struct {
	ScaleDecoder
}

func (l *LockIdentifier) Process() {
	l.Value = utiles.AddHex(utiles.BytesToHex(l.NextBytes(8)))
}

type EcdsaSignature struct {
	ScaleDecoder
}

func (e *EcdsaSignature) Process() {
	e.Value = utiles.AddHex(utiles.BytesToHex(e.NextBytes(65)))
}

type EthereumAddress struct {
	H160
}

func (e *EthereumAddress) Process() {
	e.Value = ethereum.Encode(utiles.BytesToHex(e.NextBytes(20)))
}

type Data struct {
	Enum
}

func (d *Data) Init(data scaleBytes.ScaleBytes, option *ScaleDecoderOption) {
	d.TypeMapping = &TypeMapping{
		Names: []string{"None", "Raw", "BlakeTwo256", "Sha256", "Keccak256", "ShaThree256"},
		Types: []string{"Null", "String", "H256", "H256", "H256", "H256"},
	}
	d.Enum.Init(data, option)
}

func (d *Data) Process() {
	d.Index = d.GetNextU8()
	if d.Index == 0 {
		d.Value = map[string]interface{}{"None": nil}
		return
	}

	if d.Index >= 1 && d.Index <= 33 {
		data := d.NextBytes(d.Index - 1)
		if utf8.Valid(data) {
			d.Value = map[string]interface{}{fmt.Sprintf("Raw%d", d.Index-1): string(data)}
		} else {
			d.Value = map[string]interface{}{fmt.Sprintf("Raw%d", d.Index-1): utiles.BytesToHex(data)}
		}

	}
	if d.Index >= 34 && d.Index <= 37 {
		enumKey := d.TypeMapping.Names[d.Index-32]
		d.Value = map[string]interface{}{enumKey: d.ProcessAndUpdateData(d.TypeMapping.Types[d.Index-32])}
	}
}

func (d *Data) Encode(value interface{}) string {
	typed, ok := value.(map[string]interface{})
	if !ok {
		panic("invalid Data input")
	}
	key, val, err := utiles.GetEnumValue(typed)
	if err != nil {
		panic(err)
	}
	if index := utiles.SliceIndex(key, d.TypeMapping.Names); index > -1 {
		if key == "None" {
			return Encode("U8", 0)
		}
		valStr, ok := val.(string)
		if !ok {
			panic("invalid Data value")
		}
		return Encode("U8", index+32) + Encode(d.TypeMapping.Types[index], valStr)
	}
	// raw data
	if strings.HasPrefix(key, "Raw") {
		var l int
		if _, err := fmt.Sscanf(key, "Raw%d", &l); err != nil {
			panic("invalid data Raw data key")
		} else {
			l++
			indexRaw := Encode("U8", l)
			valStr, ok := val.(string)
			if !ok {
				panic("invalid Data raw value")
			}
			if l == len(valStr) {
				return indexRaw + valStr
			}
			return indexRaw + utiles.BytesToHex([]byte(valStr))
		}
	}
	panic("invalid enum key")
}

type VoteOutcome struct{ H256 }

// OpaqueCall decodes a length-delimited call, retaining its bytes when the
// payload cannot be interpreted with the current runtime's call metadata.
type OpaqueCall struct {
	Bytes
}

// Process expands a valid call or retains its original opaque bytes.
func (f *OpaqueCall) Process() {
	f.processOpaque("Call")
}

// Encode preserves opaque hex payloads or encodes an expanded call with its
// length prefix, allowing decoded multisig arguments to be re-encoded.
func (f *OpaqueCall) Encode(value interface{}) string {
	return f.encodeOpaque("Call", value, "")
}

type GenericLookupSource struct {
	ScaleDecoder
}

func (g *GenericLookupSource) Process() {
	if len(g.Data.Data) == 32 {
		g.Value = utiles.BytesToHex(g.NextBytes(32))
		return
	}
	AccountLength := g.NextBytes(1)
	accountLength := utiles.BytesToHex(AccountLength)
	if accountLength == "ff" {
		g.Value = utiles.BytesToHex(g.NextBytes(32))
		return
	}
	offset, length := func(value []byte) (int, int) {
		first := value[0]
		switch first {
		case 0xfc:
			return 1, 2
		case 0xfd:
			return 1, 4
		case 0xfe:
			return 1, 8
		}
		return 0, 1
	}(AccountLength)
	e := ScaleDecoder{}
	indexBytes := make([]byte, 4)
	copy(indexBytes, g.Data.Data[offset:offset+length])
	e.Init(scaleBytes.ScaleBytes{Data: indexBytes}, nil)
	g.Value = strconv.Itoa(int(e.ProcessAndUpdateData("U32").(uint32)))
}

type Box struct{ ScaleDecoder }

func (b *Box) Process() {
	b.Value = b.ProcessAndUpdateData(b.SubType)
}

// WrapperOpaque confines optional inner decoding to the declared byte length.
// Undecodable payloads remain hex strings, including "0x" for empty payloads.
type WrapperOpaque struct{ ScaleDecoder }

// Process decodes the inner value without reading beyond the opaque envelope.
func (w *WrapperOpaque) Process() {
	w.processOpaque(w.SubType)
}

// Encode wraps raw opaque hex or an expanded inner value in its byte length.
func (w *WrapperOpaque) Encode(value interface{}) string {
	return w.encodeOpaque(w.SubType, value, "")
}

func (s *ScaleDecoder) encodeOpaque(subType string, value interface{}, original originalHex) string {
	var payload string
	if raw, ok := value.(string); ok && (strings.HasPrefix(raw, "0x") || raw == "" && subType == "Call") {
		payload = strings.TrimPrefix(raw, "0x")
		if _, err := hex.DecodeString(payload); err != nil {
			panic(fmt.Errorf("encode opaque payload: %w", err))
		}
	} else {
		length, body := original.compact()
		if length < 0 || length > len(body)/2 {
			length = 0
		}
		payload = body[:length*2].encode(subType, value, &ScaleDecoderOption{Metadata: s.Metadata, Spec: s.Spec, Module: s.Module})
	}
	return Encode("Compact<u32>", len(payload)/2) + payload
}

func (s *ScaleDecoder) processOpaque(subType string) {
	s.requireRemainingBytes(1)
	if prefix := s.Data.Data[s.Data.Offset]; prefix&3 == 3 && prefix>>2 != 0 {
		panic("opaque payload length exceeds u32")
	}
	length := s.ProcessAndUpdateData("Compact<u32>").(int)
	if length < 0 || uint64(length) > uint64(^uint32(0)) {
		panic("opaque payload length exceeds u32")
	}
	// Envelope corruption remains a decode error. Only inner interpretation is
	// optional; it must never consume fields following this byte vector.
	s.requireRemainingBytes(length)
	payload := s.NextBytes(length)
	raw := "0x" + utiles.BytesToHex(payload)
	s.Value = raw
	defer func() {
		if recover() != nil {
			// Opaque bytes need not encode a valid call (e.g. a stored multisig
			// approval). Preserve them rather than losing the outer extrinsic.
			s.Value = raw
		}
	}()
	inner := ScaleDecoder{}
	option := ScaleDecoderOption{Metadata: s.Metadata, Spec: s.Spec, Module: s.Module}
	inner.Init(scaleBytes.ScaleBytes{Data: payload}, &option)
	value := inner.ProcessAndUpdateData(subType)
	if inner.Data.Offset != len(payload) {
		return
	}
	s.Value = value
	s.InternalCall = append(s.InternalCall, inner.InternalCall...)
}

type Range struct{ ScaleDecoder }
type RangeInclusive struct{ Range }

func (r *Range) Process() {
	subTypeSlice := strings.Split(r.SubType, ",")
	start := r.SubType
	end := r.SubType
	if len(subTypeSlice) == 2 {
		start = subTypeSlice[0]
		end = subTypeSlice[1]
	}
	r.Value = map[string]interface{}{
		"start": r.ProcessAndUpdateData(start),
		"end":   r.ProcessAndUpdateData(end),
	}
}

type BitVec struct {
	Compact
}

func (b *BitVec) Process() {
	b.Value = b.decodeBitVec(true)
}

func (s *ScaleDecoder) decodeBitVec(keepRaw bool) string {
	length := s.decodeValue("Compact<u32>", keepRaw).(int)
	data := s.nextBytes(int(math.Ceil(float64(length)/8)), keepRaw)
	var value strings.Builder
	value.Grow(2 + len(data)*9)
	value.WriteString("0b")
	for i, v := range data {
		if i > 0 {
			value.WriteByte('_')
		}
		for bit := 7; bit >= 0; bit-- {
			value.WriteByte('0' + (v >> bit & 1))
		}
	}
	return value.String()
}

func (b *BitVec) TypeStructString() string {
	return "BitVec"
}

func (b *BitVec) Encode(value interface{}) string {
	return encodeBitVec(value, b.RawValue)
}

func encodeBitVec(value any, original string) string {
	text, ok := value.(string)
	if !ok {
		panic("invalid BitVec input")
	}
	text = strings.TrimPrefix(text, "0b")
	if text == "" {
		return "00"
	}

	data := make([]byte, 0, len(text)/9+1)
	bits := 0
	for group := range strings.SplitSeq(text, "_") {
		v, err := strconv.ParseUint(group, 2, 8)
		if err != nil || len(group) > 8 || bits%8 != 0 {
			panic("invalid BitVec input")
		}
		data = append(data, byte(v))
		bits += len(group)
	}
	payload := utiles.BytesToHex(data)
	if bits%8 == 0 && original != "" {
		bits = originalBitLength(original, payload, bits)
	}
	return Encode("Compact<u32>", bits) + payload
}

// Decoded strings display all eight bits of the final byte, including padding.
// Recover the bit count only when the compact prefix fits this payload and the
// original bytes match. A changed value or invalid hint gets its own length.
func originalBitLength(original, payload string, full int) int {
	bits, body := originalHex(original).compact()
	if bits <= full-8 || bits > full || len(body) < len(payload) {
		return full
	}
	if !strings.EqualFold(string(body[:len(payload)]), payload) {
		return full
	}
	return bits
}
