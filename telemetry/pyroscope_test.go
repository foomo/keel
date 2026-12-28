package telemetry_test

import (
	"runtime/pprof"
	"testing"

	"github.com/foomo/keel/telemetry"
	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/attribute"
)

func TestPyroscopeLabels(t *testing.T) {
	t.Parallel()

	ctx := pprof.WithLabels(t.Context(), telemetry.PyroscopeLabels(
		attribute.String("shop.name", "demo"),
		attribute.Int("shop.id", 42),
		attribute.Bool("cached", true),
		attribute.Float64("ratio", 1.5),
		attribute.StringSlice("tags", []string{"a", "b"}),
		attribute.String("", "invalid"),
	))

	labels := map[string]string{}

	pprof.ForLabels(ctx, func(key, value string) bool {
		labels[key] = value
		return true
	})

	assert.Equal(t, map[string]string{
		"shop_name": "demo",
		"shop_id":   "42",
		"cached":    "true",
		"ratio":     "1.5",
		"tags":      `["a","b"]`,
	}, labels)
}
