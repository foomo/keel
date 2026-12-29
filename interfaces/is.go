package interfaces

// Is reports whether v implements T and returns the asserted value.
// When v does not implement T the returned value is the zero value of T
// and ok is false.
func Is[T any](v any) (T, bool) {
	t, ok := v.(T)
	return t, ok
}
