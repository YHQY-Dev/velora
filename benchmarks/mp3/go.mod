module github.com/YHQY-Dev/velora/benchmarks/mp3

go 1.27.0

require (
	github.com/gen2brain/mp3 v0.1.2
	github.com/tphakala/go-mp3 v0.5.0
)

require (
	github.com/YHQY-Dev/velora/v2 v2.0.0
	github.com/tphakala/simd v1.16.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace github.com/YHQY-Dev/velora/v2 => ../..
