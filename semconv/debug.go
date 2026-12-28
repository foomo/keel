package semconv

import (
	"go.opentelemetry.io/otel/attribute"
)

const (
	// DebugEnabledKey is the key for debug.enabled.
	//
	// Deprecated: Use SamplingPriorityKey of
	// github.com/foomo/opentelemetry-go/semconv instead.
	DebugEnabledKey = attribute.Key("debug.enabled")
)

// DebugEnabled returns a new attribute.KeyValue for debug.enabled.
//
// Deprecated: Use SamplingPriority of
// github.com/foomo/opentelemetry-go/semconv instead.
func DebugEnabled(v bool) attribute.KeyValue {
	return DebugEnabledKey.Bool(v)
}
