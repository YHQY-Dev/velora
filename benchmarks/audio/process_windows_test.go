package audio

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows time.Now may advance in ~0.5 ms ticks. Measure short reads
// using the performance counter and reuse one output cell per worker.
func stopwatch() func() int64 {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	var freq, now int64
	if ok, _, err := kernel.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq))); ok == 0 {
		panic(err)
	}
	counter := kernel.NewProc("QueryPerformanceCounter")
	return func() int64 {
		if ok, _, err := counter.Call(uintptr(unsafe.Pointer(&now))); ok == 0 {
			panic(err)
		}
		return now/freq*1e9 + (now%freq)*1e9/freq
	}
}

var memoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

func process() (cpuNS, peakBytes uint64) {
	var a, b, k, u windows.Filetime
	h := windows.CurrentProcess()
	if err := windows.GetProcessTimes(h, &a, &b, &k, &u); err != nil {
		panic(err)
	}
	ticks := func(v windows.Filetime) uint64 { return uint64(v.HighDateTime)<<32 | uint64(v.LowDateTime) }
	// PROCESS_MEMORY_COUNTERS contains two DWORDs followed by eight SIZE_Ts.
	var m struct {
		size, faults uint32
		peak         uintptr
		rest         [7]uintptr
	}
	m.size = uint32(unsafe.Sizeof(m))
	if ok, _, err := memoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.size)); ok == 0 {
		panic(err)
	}
	return (ticks(k) + ticks(u)) * 100, uint64(m.peak)
}
