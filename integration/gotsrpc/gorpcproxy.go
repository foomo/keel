package gotsrpc

// GoRPCProxy is a gotsrpc GoRPC proxy that can be started and stopped.
type GoRPCProxy interface {
	// Start starts the proxy and returns an error if that fails. It must not block.
	Start() error
	// Stop stops the proxy. It is only called after a successful Start.
	Stop()
}
