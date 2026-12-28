// Package interfaces defines small structural interface contracts used
// throughout keel to describe the lifecycle and identity of services and
// resources: closing, shutting down, stopping, unsubscribing, pinging,
// naming, and self-documenting.
//
// Each lifecycle family (Closer, Shutdowner, Stopper, Unsubscriber) is declared
// in four shapes covering the common Go patterns:
//
//   - the unadorned method (no return, no context),
//   - the variant that returns an error,
//   - the variant that accepts a [context.Context],
//   - the variant that accepts a [context.Context] and returns an error.
//
// A pinger only has the two shapes that return an error, [ErrorPinger] and
// [ErrorPingerWithContext].
//
// For every named interface X declared here except [Readmer] there is a paired
// helper IsX(v any) (X, bool) that performs the type assertion. All such helpers
// are thin wrappers around the generic [Is].
package interfaces
