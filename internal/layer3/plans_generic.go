//go:build (!amd64 && !arm64) || purego

package layer3

type pairPlans struct{}

func preparePairs()                                                       {}
func acceleratedPairs(_ *lookup, _ *cursor, _ int, x []float64) []float64 { return x }
