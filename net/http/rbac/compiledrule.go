package rbac

// CompiledRule is a [Rule] prepared for matching. For prefix
// rules the trailing "*" is stripped once at compile-time so the hot
// path only does prefix comparisons.
type CompiledRule struct {
	// Raw is the source rule as declared in configuration.
	Raw      Rule
	prefix   string // populated iff isPrefix
	isPrefix bool
}
