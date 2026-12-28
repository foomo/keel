package log_test

import (
	"time"

	"github.com/foomo/keel/log"
	keelsemconv "github.com/foomo/keel/semconv"
	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"
)

func ExampleAttribute() {
	l := zap.NewExample()
	l.Info("handled", log.Attribute(keelsemconv.Duration(1500*time.Millisecond)))

	// Output:
	// {"level":"info","msg":"handled","duration":1.5}
}

func ExampleAttributes() {
	l := zap.NewExample()
	l.Info("stored", log.Attributes(
		attribute.String("order.id", "42"),
		attribute.Int("order.items", 3),
	)...)

	// Output:
	// {"level":"info","msg":"stored","order_id":"42","order_items":3}
}
