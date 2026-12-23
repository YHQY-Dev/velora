module github.com/YHQY-Dev/velora/benchmarks/audio

go 1.27.0

replace github.com/YHQY-Dev/velora => ../..

require (
	github.com/YHQY-Dev/velora v0.0.0
	github.com/gen2brain/aac v0.2.1
	github.com/gen2brain/mp3 v0.1.2
	github.com/jfreymuth/oggvorbis v1.0.5
	github.com/pion/opus v0.2.0
)

require (
	github.com/jfreymuth/vorbis v1.0.2 // indirect
	golang.org/x/sys v0.20.0 // indirect
)
