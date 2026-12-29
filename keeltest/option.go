package keeltest

import (
	"github.com/foomo/keel/telemetry"
	"github.com/spf13/viper"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// Option configures a [Server].
type Option func(inst *Server)

// WithLogger sets the server logger. Defaults to a no-op logger.
func WithLogger(l *zap.Logger) Option {
	return func(inst *Server) {
		inst.l = l
	}
}

// WithLogFields adds fields to the server logger. It must be applied after
// [WithLogger] to affect a custom logger.
func WithLogFields(fields ...zap.Field) Option {
	return func(inst *Server) {
		inst.l = inst.l.With(fields...)
	}
}

// WithConfig sets the server config. Defaults to [config.Config].
func WithConfig(c *viper.Viper) Option {
	return func(inst *Server) {
		inst.c = c
	}
}

// WithMeterProvider sets the provider of the meter returned by [Server.Meter].
// Defaults to the global meter provider, which [telemetry.Meter] still uses.
func WithMeterProvider(v metric.MeterProvider) Option {
	return func(inst *Server) {
		inst.meter = v.Meter(telemetry.Name,
			metric.WithInstrumentationVersion(telemetry.Version()),
			metric.WithSchemaURL(semconv.SchemaURL),
		)
	}
}

// WithTracerProvider sets the provider of the tracer returned by
// [Server.Tracer]. Defaults to the global tracer provider, which
// [telemetry.Tracer] still uses.
func WithTracerProvider(v trace.TracerProvider) Option {
	return func(inst *Server) {
		inst.tracer = v.Tracer(telemetry.Name,
			trace.WithInstrumentationVersion(telemetry.Version()),
			trace.WithSchemaURL(semconv.SchemaURL),
		)
	}
}
