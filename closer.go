package keel

import (
	"context"
	"reflect"
	"slices"

	"github.com/foomo/keel/interfaces"
	"github.com/foomo/keel/log"
	keelsemconv "github.com/foomo/keel/semconv"
	"go.uber.org/zap"
)

// closeAll calls the matching close method on every given closer, one after
// another. ctx is passed to closers that accept a context; the others are waited
// for, even if ctx is done. Nil closers are skipped. Failures are logged but do not stop
// the remaining closers from being closed. It is shared by Server graceful
// shutdown and Job finalization to keep the closer interface contract in one place.
func closeAll(ctx context.Context, l *zap.Logger, closers []any) {
	for _, closer := range closers {
		if closer == nil {
			continue
		}

		cl := log.WithAttributes(l, keelsemconv.KeelCloserType(closer))
		if err := closeOne(ctx, closer); err != nil {
			log.WithError(cl, err).Warn("keel closer failed")
		} else {
			cl.Debug("keel closer closed")
		}
	}
}

// closeOne calls the matching close method of closer, passing ctx if it is
// accepted, and returns its error. It returns nil if closer has no such method.
func closeOne(ctx context.Context, closer any) error {
	switch c := closer.(type) {
	case interfaces.Closer:
		c.Close()
	case interfaces.ErrorCloser:
		return c.Close()
	case interfaces.CloserWithContext:
		c.Close(ctx)
	case interfaces.ErrorCloserWithContext:
		return c.Close(ctx)
	case interfaces.Shutdowner:
		c.Shutdown()
	case interfaces.ErrorShutdowner:
		return c.Shutdown()
	case interfaces.ShutdownerWithContext:
		c.Shutdown(ctx)
	case interfaces.ErrorShutdownerWithContext:
		return c.Shutdown(ctx)
	case interfaces.Stopper:
		c.Stop()
	case interfaces.ErrorStopper:
		return c.Stop()
	case interfaces.StopperWithContext:
		c.Stop(ctx)
	case interfaces.ErrorStopperWithContext:
		return c.Stop(ctx)
	case interfaces.Unsubscriber:
		c.Unsubscribe()
	case interfaces.ErrorUnsubscriber:
		return c.Unsubscribe()
	case interfaces.UnsubscriberWithContext:
		c.Unsubscribe(ctx)
	case interfaces.ErrorUnsubscriberWithContext:
		return c.Unsubscribe(ctx)
	}

	return nil
}

// IsCloser reports whether v implements any of the closer interfaces declared
// in [github.com/foomo/keel/interfaces] (Closer, Shutdowner, Stopper or
// Unsubscriber in any of their error or context variants).
func IsCloser(v any) bool {
	switch v.(type) {
	case interfaces.Closer,
		interfaces.ErrorCloser,
		interfaces.CloserWithContext,
		interfaces.ErrorCloserWithContext,
		interfaces.Shutdowner,
		interfaces.ErrorShutdowner,
		interfaces.ShutdownerWithContext,
		interfaces.ErrorShutdownerWithContext,
		interfaces.Stopper,
		interfaces.ErrorStopper,
		interfaces.StopperWithContext,
		interfaces.ErrorStopperWithContext,
		interfaces.Unsubscriber,
		interfaces.ErrorUnsubscriber,
		interfaces.UnsubscriberWithContext,
		interfaces.ErrorUnsubscriberWithContext:
		return true
	default:
		return false
	}
}

// contains reports whether s holds v. Values that cannot be compared, such as
// funcs, are never considered equal.
func contains[T comparable](s []T, v T) bool {
	return reflect.ValueOf(v).Comparable() && slices.Contains(s, v)
}
