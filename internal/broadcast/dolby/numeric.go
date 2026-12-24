package dolby

func min[T ~int | ~uint | ~int32 | ~uint32 | ~float32 | ~float64](a, b T) T {
	if a < b {
		return a
	}
	return b
}
func max[T ~int | ~uint | ~int32 | ~uint32 | ~float32 | ~float64](a, b T) T {
	if a > b {
		return a
	}
	return b
}
func clear[T any](p []T) {
	var zero T
	for i := range p {
		p[i] = zero
	}
}
