module github.com/foomo/keel/persistence/postgres

go 1.27.0

replace github.com/foomo/keel => ../../

require (
	github.com/foomo/go v0.17.1
	github.com/foomo/keel v0.31.0
	github.com/lib/pq v1.12.3
	github.com/pkg/errors v0.9.1
	go.uber.org/zap v1.28.0
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/fbiville/markdown-table-formatter v0.3.0 // indirect
	github.com/foomo/opentelemetry-go v0.5.0 // indirect
	github.com/stretchr/testify v1.12.1 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
)
