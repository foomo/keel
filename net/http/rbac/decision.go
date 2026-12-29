package rbac

// Decision is the result of evaluating a single request against a
// [Matcher].
type Decision struct {
	// Outcome is the verdict for the request.
	Outcome Outcome
	// Rule is the matched rule, or nil if the default policy applied.
	Rule *CompiledRule
	// Roles are the roles returned by the extractor.
	Roles []string
	// Authed is the authentication state returned by the extractor.
	Authed bool
}
