package gotsrpc

// GoRPCClient is a gotsrpc GoRPC client that can be started and stopped.
type GoRPCClient interface {
	// Start starts the client. It must not block.
	Start()
	// Stop stops the client.
	Stop()
}
