package telemetry

import (
	"strings"

	"github.com/grafana/pyroscope-go"
	"go.opentelemetry.io/otel/attribute"
)

// PyroscopeLabels converts the valid attributes in kv to pyroscope labels,
// replacing dots in keys with underscores. Values that are not strings are
// formatted with [attribute.Value.String].
func PyroscopeLabels(kv ...attribute.KeyValue) pyroscope.LabelSet {
	var labels []string

	for _, value := range kv {
		if value.Valid() {
			labels = append(labels, strings.ReplaceAll(string(value.Key), ".", "_"), value.Value.String())
		}
	}

	return pyroscope.Labels(labels...)
}
