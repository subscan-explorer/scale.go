package runtime_test

import (
	"encoding/hex"
	"testing"

	"github.com/itering/scale.go/runtime"
	"github.com/stretchr/testify/require"
)

var encodedHex string

func BenchmarkCompileStatemint(b *testing.B) {
	data := statemint(b).metadata
	b.ReportAllocs()
	for b.Loop() {
		if _, err := runtime.Compile(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompiledStatemint(b *testing.B) { benchmarkBatch(b, []block{statemint(b)}) }

func BenchmarkCompiledSubscan(b *testing.B) { benchmarkBatch(b, subscan(b)) }

// Each iteration covers the entire corpus. Parsing network hex, compiling
// metadata and preparing the transactions to encode are outside the timer.
func benchmarkBatch(b *testing.B, blocks []block) {
	runtimes := make([]*runtime.Runtime, len(blocks))
	txs := make([][]*runtime.Extrinsic, len(blocks))
	for i, f := range blocks {
		r := f.compile(b)
		runtimes[i] = r
		for _, raw := range f.txs {
			tx, err := r.DecodeExtrinsic(raw)
			require.NoError(b, err)
			txs[i] = append(txs[i], tx)
		}
	}
	b.Run("GenericDecode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for i, f := range blocks {
				for _, raw := range f.txs {
					if _, err := runtimes[i].DecodeGenericExtrinsic(raw); err != nil {
						b.Fatal(err)
					}
				}
				if f.events != nil {
					if _, err := runtimes[i].DecodeEventMaps(f.events); err != nil {
						b.Fatal(err)
					}
				}
			}
		}
	})
	b.Run("TypedDecode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for i, f := range blocks {
				for _, raw := range f.txs {
					if _, err := runtimes[i].DecodeExtrinsic(raw); err != nil {
						b.Fatal(err)
					}
				}
				if f.events != nil {
					if _, err := runtimes[i].DecodeEvents(f.events); err != nil {
						b.Fatal(err)
					}
				}
			}
		}
	})
	for _, asHex := range []bool{false, true} {
		name := "TypedEncode"
		if asHex {
			name = "TypedEncodeHex"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for i, items := range txs {
					for _, tx := range items {
						data, err := runtimes[i].AppendExtrinsic(nil, tx)
						if err != nil {
							b.Fatal(err)
						}
						if asHex {
							encodedHex = hex.EncodeToString(data)
						}
					}
				}
			}
		})
	}
}
