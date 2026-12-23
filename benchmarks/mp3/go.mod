module github.com/YHQY-Dev/velora/benchmarks/mp3

go 1.27.0

replace github.com/YHQY-Dev/velora => ../..

require (
	github.com/YHQY-Dev/velora v0.0.0
	github.com/gen2brain/mp3 v0.1.2
	github.com/tphakala/go-mp3 v0.5.0
)

require (
	github.com/tphakala/simd v1.16.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)
