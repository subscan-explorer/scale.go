// Package codec passes the original argument bytes between the extrinsic
// and type codecs without changing the public encoding API.
package codec

// Argument pairs the current value with the original hex starting at its
// wire position. Only the length of an unchanged padded BitVec needs it.
type Argument struct {
	Value any
	Raw   string
}
