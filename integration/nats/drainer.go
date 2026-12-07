package nats

import (
	"context"
	"errors"
	"time"

	"github.com/nats-io/nats.go"
)

// drainer is the shutdown closer for a connection made by [Connect]. It drains
// the connection instead of closing it, so that messages being handled are
// finished and their replies and acks are flushed before the connection closes.
type drainer struct {
	conn *nats.Conn
}

// Close drains the connection and waits until it has closed or ctx is done,
// then closes it.
func (d *drainer) Close(ctx context.Context) error {
	defer d.conn.Close()

	// Drain returns ErrConnectionReconnecting after closing the connection
	// itself: there is nothing left to drain, so it is not a closer failure.
	if err := d.conn.Drain(); errors.Is(err, nats.ErrConnectionClosed) || errors.Is(err, nats.ErrConnectionReconnecting) {
		return nil
	} else if err != nil {
		return err
	}

	// Drain closes the connection when it is done. Poll for that: Connect sets
	// NoCallbacksAfterClientClose, so the ClosedHandler is not called.
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for !d.conn.IsClosed() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}

	return nil
}
