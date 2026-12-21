// Contract lib for the Listus extension: value types and ports only, no
// persistence, no facades, no transports. Its only dependency is the
// dependency-free action-specification module, so any host can consume it
// cheaply — keep it that way.
module github.com/sneat-co/sneat-ext-contracts/listus

go 1.27.0

toolchain go1.27.5

require (
	github.com/dal-go/dalgo v0.105.5
	github.com/sneat-co/sneat-go-core v0.91.12
	github.com/sneat-co/sneat-go-core/convospec v0.1.3
)

require (
	github.com/RoaringBitmap/roaring/v2 v2.34.0 // indirect
	github.com/bits-and-blooms/bitset v1.29.0 // indirect
	github.com/dal-go/record v0.1.6-0.20261201094123-a7001b3b931a // indirect
	github.com/mschoch/smat v0.2.0 // indirect
	github.com/strongo/random v0.0.3 // indirect
	github.com/strongo/validation v0.0.21 // indirect
	golang.org/x/sys v0.49.0 // indirect
)
