package zap_test

import (
	"testing"

	otelzap "github.com/foomo/keel/internal/otel/exporters/zap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// TestExporter_severity asserts every severity is written with a valid level
// and that exporting a fatal record neither panics nor exits.
func TestExporter_severity(t *testing.T) {
	tests := []struct {
		severity log.Severity
		want     zapcore.Level
	}{
		{log.SeverityUndefined, zapcore.InfoLevel},
		{log.SeverityTrace1, zapcore.DebugLevel},
		{log.SeverityDebug4, zapcore.DebugLevel},
		{log.SeverityInfo1, zapcore.InfoLevel},
		{log.SeverityInfo2, zapcore.InfoLevel},
		{log.SeverityWarn4, zapcore.WarnLevel},
		{log.SeverityError3, zapcore.ErrorLevel},
		{log.SeverityFatal1, zapcore.DPanicLevel},
		{log.SeverityFatal2, zapcore.PanicLevel},
		{log.SeverityFatal3, zapcore.FatalLevel},
		{log.SeverityFatal4, zapcore.FatalLevel},
	}

	for _, tt := range tests {
		t.Run(tt.severity.String(), func(t *testing.T) {
			core, logs := observer.New(zap.DebugLevel)

			exp, err := otelzap.New(zap.New(core, zap.Development()))
			require.NoError(t, err)

			var record sdklog.Record
			record.SetSeverity(tt.severity)

			require.NotPanics(t, func() {
				require.NoError(t, exp.Export(t.Context(), []sdklog.Record{record}))
			})
			require.Equal(t, 1, logs.Len())
			assert.Equal(t, tt.want, logs.All()[0].Level)
		})
	}
}
