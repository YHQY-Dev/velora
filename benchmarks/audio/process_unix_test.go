//go:build linux || darwin

package audio

import (
	"runtime"
	"syscall"
	"time"
)

func stopwatch() func() int64 {
	start := time.Now()
	return func() int64 { return time.Since(start).Nanoseconds() }
}

func process() (cpuNS, peakBytes uint64) {
	var r syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
		panic(err)
	}
	peakBytes = uint64(r.Maxrss)
	if runtime.GOOS != "darwin" {
		peakBytes *= 1024
	}
	return uint64(r.Utime.Nano() + r.Stime.Nano()), peakBytes
}
