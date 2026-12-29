// Package keelassert provides inline snapshot assertions in the style of
// [github.com/stretchr/testify/assert], see [keeltest.Inline]. Failed
// assertions mark the test as failed and continue. Values that cannot be stored
// inline, such as empty or multi-line ones, and JSON marshal errors stop the
// test.
package keelassert
