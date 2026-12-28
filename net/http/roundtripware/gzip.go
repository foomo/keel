package roundtripware

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"sync"

	stdhttp "github.com/foomo/gostandards/http"
	"github.com/klauspost/compress/gzhttp"
	"github.com/klauspost/compress/gzip"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

type (
	// GZipOptions configures the [GZip] RoundTripware.
	GZipOptions struct {
		// CompressionLevel is the gzip compression level.
		CompressionLevel int
		// MinSize is the minimum request Content-Length in bytes to compress.
		MinSize int
	}
	// GZipOption configures [GZipOptions].
	GZipOption func(*GZipOptions)
)

// DefaultGZipOptions holds the defaults used by [GZip]: the default
// compression level and a minimum size of 1024 bytes.
var DefaultGZipOptions = GZipOptions{
	CompressionLevel: gzip.DefaultCompression,
	MinSize:          1024,
}

// GZipWithLevel allows setting a specific compression level for gzip (default: gzip.DefaultCompression).
func GZipWithLevel(v int) GZipOption {
	return func(o *GZipOptions) {
		o.CompressionLevel = v
	}
}

// GZipWithMinSize allows setting a minimum request body length to apply gzip compression (default: 1024 bytes).
func GZipWithMinSize(v int) GZipOption {
	return func(o *GZipOptions) {
		o.MinSize = v
	}
}

// GZip returns a RoundTripware that gzip-compresses request bodies whose
// Content-Length is at least MinSize and that are not already gzip encoded,
// and transparently decompresses gzip and zstd responses. Responses are not
// decompressed if the request sets Accept-Encoding or Range, or is a HEAD request.
// It panics if the compression level is invalid.
func GZip(opts ...GZipOption) RoundTripware {
	o := DefaultGZipOptions

	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	if _, err := gzip.NewWriterLevel(nil, o.CompressionLevel); err != nil {
		panic(err)
	}

	return func(l *zap.Logger, next Handler) Handler {
		pool := sync.Pool{
			New: func() any {
				// the level is validated above
				w, _ := gzip.NewWriterLevel(nil, o.CompressionLevel)
				return w
			},
		}
		wrapper := gzhttp.Transport(RoundTripperFunc(next))

		return func(r *http.Request) (*http.Response, error) {
			span := trace.SpanFromContext(r.Context())
			if span.IsRecording() {
				span.AddEvent("GZip")
			}

			// Check if the request has a body
			if r.Body != nil && r.Header.Get(stdhttp.HeaderContentEncoding.String()) != stdhttp.EncodingGzip.String() && r.ContentLength >= int64(o.MinSize) {
				// Create a buffer to store the gzipped data
				var buf bytes.Buffer

				// Get a gzip writer from the pool
				gzipWriter, ok := pool.Get().(*gzip.Writer)
				if !ok {
					return nil, errors.New("gzip writer: not a gzip writer")
				}
				// Reset the gzip writer to use the buffer
				gzipWriter.Reset(&buf)
				// Return the gzip writer to the pool for reuse
				defer pool.Put(gzipWriter)

				// Copy the request body into the gzip writer
				_, err := io.Copy(gzipWriter, r.Body)
				if err != nil {
					return nil, errors.Wrap(err, "failed to copy body")
				}

				// Close the gzip writer to flush any remaining data
				if err := gzipWriter.Close(); err != nil {
					return nil, errors.Wrap(err, "failed to close gzip writer")
				}

				// Close the original request body
				if err := r.Body.Close(); err != nil {
					return nil, errors.Wrap(err, "failed to close request body")
				}

				// Replace the body with the gzipped body, also if the request is sent
				// again. A RoundTripper must not change the original request.
				compressed := buf.Bytes()
				r = r.Clone(r.Context())
				r.GetBody = func() (io.ReadCloser, error) {
					return io.NopCloser(bytes.NewReader(compressed)), nil
				}
				r.Body = io.NopCloser(bytes.NewReader(compressed))

				// Set Content-Encoding header to indicate gzip compression
				r.Header.Set(stdhttp.HeaderContentEncoding.String(), stdhttp.EncodingGzip.String())

				// Optional: Set the Content-Length header
				cotentLength := len(compressed)
				r.Header.Set(stdhttp.HeaderContentLength.String(), strconv.Itoa(cotentLength))
				r.ContentLength = int64(cotentLength)
			}

			return wrapper.RoundTrip(r)
		}
	}
}
