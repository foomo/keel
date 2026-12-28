package rbac

// Rule declares allow/deny role lists for a single path pattern.
//
// Path is either an exact request path (e.g. "/api/foo/GetBar") or a
// prefix ending in "*" (e.g. "/api/foo/*"). The "*" matches the empty
// string and any suffix: "/api/foo/*" matches both "/api/foo" and
// "/api/foo/anything".
//
// Semantics applied to (AllowRoles, DenyRoles) against the request's
// roles:
//
//	pass iff (len(AllowRoles) == 0 || roles ∩ AllowRoles ≠ ∅)
//	         && roles ∩ DenyRoles == ∅
//
// An empty DenyRoles list means "no explicit exclusions". An empty
// AllowRoles list admits every caller that hits no DenyRoles entry,
// including unauthenticated ones, regardless of DefaultPolicy. A rule
// with both lists empty therefore makes its path public.
type Rule struct {
	// Exact request path (e.g. "/api/foo/GetBar") or a prefix ending in
	// '*' (e.g. "/api/foo/*"). The '*' suffix matches the empty string and any suffix.
	Path string `yaml:"path" mapstructure:"path" jsonschema:"required,pattern=^/,minLength=1"`
	// Roles granted access. Empty or omitted admits every caller that hits no denyRoles entry, including unauthenticated ones.
	AllowRoles []string `yaml:"allowRoles" mapstructure:"allowRoles" jsonschema:"uniqueItems,minLength=1"`
	// Roles denied access. Evaluated before allowRoles; a match here rejects regardless of allowRoles.
	DenyRoles []string `yaml:"denyRoles"  mapstructure:"denyRoles" jsonschema:"uniqueItems,minLength=1"`
}
