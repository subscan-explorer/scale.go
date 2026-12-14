package types

import (
	"testing"

	"github.com/itering/scale.go/types/scaleBytes"
	"github.com/itering/scale.go/utiles"
	"github.com/shopspring/decimal"
)

func BenchmarkDecodeU32(b *testing.B) {
	data := utiles.HexToBytes("64000000")
	b.ReportAllocs()
	for b.Loop() {
		decoder := ScaleDecoder{}
		decoder.Init(scaleBytes.ScaleBytes{Data: data}, nil)
		_ = decoder.ProcessAndUpdateData("U32")
	}
}

func BenchmarkDecodeRegistrationBalanceOf(b *testing.B) {
	data := utiles.HexToBytes("04010000000200a0724e180900000000000000000000000d505552455354414b452d30310e507572655374616b65204c74641b68747470733a2f2f7777772e707572657374616b652e636f6d2f000000000d40707572657374616b65636f")
	b.ReportAllocs()
	for b.Loop() {
		decoder := ScaleDecoder{}
		decoder.Init(scaleBytes.ScaleBytes{Data: data}, nil)
		_ = decoder.ProcessAndUpdateData("Registration<BalanceOf>")
	}
}

func BenchmarkEncodeCompactBalance(b *testing.B) {
	value := decimal.NewFromInt32(750000000)
	b.ReportAllocs()
	for b.Loop() {
		_ = Encode("Compact<Balance>", value)
	}
}

func BenchmarkDecodeCompactU32(b *testing.B) {
	data := utiles.HexToBytes("9101")
	b.ReportAllocs()
	for b.Loop() {
		var decoder ScaleDecoder
		decoder.Init(scaleBytes.ScaleBytes{Data: data}, nil)
		_ = decoder.ProcessAndUpdateData("Compact<u32>")
	}
}

func BenchmarkVecU32(b *testing.B) {
	values := make([]uint32, 256)
	for i := range values {
		values[i] = uint32(1000 + i)
	}
	data := utiles.HexToBytes(Encode("Vec<u32>", values))
	var d ScaleDecoder
	d.Init(scaleBytes.ScaleBytes{Data: data}, nil)
	decoded := d.ProcessAndUpdateData("Vec<u32>")
	b.Run("Decode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var decoder ScaleDecoder
			decoder.Init(scaleBytes.ScaleBytes{Data: data}, nil)
			_ = decoder.ProcessAndUpdateData("Vec<u32>")
		}
	})
	b.Run("Encode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = Encode("Vec<u32>", values)
		}
	})
	b.Run("Reencode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = Encode("Vec<u32>", decoded)
		}
	})
}
