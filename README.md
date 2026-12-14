# Scale Codec in Golang

Scale Codec written by golang, reference from [polkascan/py-scale-codec](https://github.com/polkascan/py-scale-codec).

## Features

- [x] Decode
- [x] Encode
- [x] Metadata decode (V11–V16)
- [x] Extrinsic decode
- [x] EventRecord decode
- [x] Custom type reg
- [x] Reg special version type

### Reusing portable metadata

The optional [runtime package](runtime) compiles V14–V16 metadata into a
read-only set of SCALE plans. The original API remains available, including
its custom type registry and support for older metadata.

```go
import codec "github.com/itering/scale.go/runtime"

func reencode(rt *codec.Runtime, raw []byte) ([]byte, error) {
    tx, err := rt.DecodeExtrinsic(raw)
    if err != nil {
        return nil, err
    }
    return rt.AppendExtrinsic(nil, tx)
}
```

Call `codec.Compile(metadataBytes)` once per exact metadata snapshot. Both
raw metadata and the RPC `Option<OpaqueMetadata>` envelope are accepted.
Share the result across goroutines. If caching, include the network and
metadata hash in the key, and evict snapshots you no longer use. A spec
number alone can identify different layouts on different chains.

- `DecodeExtrinsic` expects a complete compact-length-prefixed transaction.
  `DecodeEvents` reads the entire `System.Events` vector. Both reject trailing
  data. Their typed results contain ordered fields and borrow byte slices
  from the input. Keep the input unchanged while using them. Use a separate
  destination for `AppendExtrinsic` and `AppendEvents`.
- `Value.Number` stores small unsigned values, enum and option tags, and
  bit counts. `Value.Bytes` stores byte strings, opaque data and wide integers.
  `Value.Children` holds nested fields. Encoding uses the current fields.
  The decoded hash describes the original transaction. Editing a signed
  transaction requires signing it again.
- `StorageType` resolves a pallet storage value to its portable ID for
  `Decode` and `Append`. IDs and decoded values belong to their own snapshot.
- `DecodeGenericExtrinsic` and `DecodeEventMaps` project portable layouts
  into the existing Go result types, including hex fields. Use the original
  API for custom overrides, unframed transactions, or unsupported layouts
  (`errors.Is(err, codec.ErrUnsupported)`). The compiled path uses only
  metadata definitions and never updates the global registry.

To run the optional historical block comparisons and benchmarks, set
`SUBSCAN_BLOCK_DECODE_FIXTURE_DIR` to the absolute path of Subscan's
`libs/substrate/testdata/block_decode` directory, then run
`go test -count=1 . ./runtime` and
`go test -run '^$' -bench 'Statemint|CompiledSubscan' -benchmem . ./runtime`.

### Versioned transaction extensions

V5 general extrinsics (`0x45`) select their extension layout from V16 metadata
using `transaction_extension_version`. Decoding exposes the account and signature
from `VerifyMultiSignature`, along with nonce, era, tip, and the transaction hash.
The extension values are retained for byte-for-byte re-encoding, including `None`
options. V4 signed extrinsics use the version-zero layout.

Supply V16 metadata from the matching runtime when decoding a nonzero extension
version. V14/V15 metadata only describes version zero; unsupported versions and
invalid extension indexes fail explicitly instead of attempting the wrong layout.
As with other invalid SCALE input, `ExtrinsicDecoder.Process` reports decode
failures by panicking; `GenericExtrinsic.Encode` returns an error for missing or
unsupported extension layouts. V16 view function IDs are decoded as 32 bytes.

### Re-encoding bit vectors

SCALE stores the number of bits in a `BitVec`. Decoding still displays each
byte as eight digits. Keep `ParamsRaw` when re-encoding a decoded extrinsic so
the encoder can recover the original length of an unchanged padded value.
The encoder reads the current parameters, including any edits.

For a new value, use a shorter final group to specify a partial byte.
`types.Encode("BitVec", "0b11011110_00000")` encodes 13 bits as `34de00`.
A standalone string with two full groups specifies 16 bits.

## Installation

```bash
go get -u github.com/itering/scale.go
```

## Test

```bash
go test ./... --cover -v 
```

To replay Subscan's archive fixtures, set `SUBSCAN_BLOCK_DECODE_FIXTURE_DIR`
to the local `libs/substrate/testdata/block_decode` directory and run
`go test -run '^TestSubscanBlockExtrinsicRoundTrip$' -count=1 -v .`.

Docker
```bash
docker build -t scale_go .
docker run -it scale_go
```

## Resources

- [Subscan](https://www.subscan.io)
- [Subscan Open-source](https://github.com/itering/subscan-essentials)
- [Polkadot.js](http://polkadot.js.org/)

## Contributing

Bug reports and pull requests are welcome on GitHub at https://github.com/itering/scale.go

## License

The package is available as open source under the terms of the [MIT License](https://opensource.org/licenses/MIT).
