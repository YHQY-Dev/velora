// Package audio describes the planar PCM produced by the broadcast codecs.
package audio

import "sync"

// Tables initializes immutable codec constants only when that codec is used.
func Tables[T any](build func() T) func() T {
	var once sync.Once
	var value T
	return func() T { once.Do(func() { value = build() }); return value }
}

type Channel uint32

const (
	FrontLeft   Channel = 1
	FrontRight  Channel = 2
	FrontCenter Channel = 4
	Mono                = FrontCenter
	Subwoofer   Channel = 8
	BackLeft    Channel = 16
	BackRight   Channel = 32
	BackCenter  Channel = 256
	SideLeft    Channel = 512
	SideRight   Channel = 1024
)

type Format struct {
	RateHz int
	Layout []Channel
}

func Layout(n int) []Channel {
	if n == 1 {
		return []Channel{Mono}
	}
	return []Channel{FrontLeft, FrontRight}
}
