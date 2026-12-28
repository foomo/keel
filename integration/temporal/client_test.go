package keeltemporal_test

import (
	"context"
	"net"
	"testing"

	keeltemporal "github.com/foomo/keel/integration/temporal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/namespace/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/api/workflowservice/v1"
	"google.golang.org/grpc"
)

// namespaceServer is a Temporal server that only knows namespaces.
type namespaceServer struct {
	workflowservice.UnimplementedWorkflowServiceServer

	state       enums.NamespaceState
	describeErr error
	registerErr error
	calls       []string
}

func (s *namespaceServer) GetSystemInfo(context.Context, *workflowservice.GetSystemInfoRequest) (*workflowservice.GetSystemInfoResponse, error) {
	return &workflowservice.GetSystemInfoResponse{}, nil
}

func (s *namespaceServer) DescribeNamespace(_ context.Context, r *workflowservice.DescribeNamespaceRequest) (*workflowservice.DescribeNamespaceResponse, error) {
	s.calls = append(s.calls, "describe")
	if s.describeErr != nil {
		return nil, serviceerror.ToStatus(s.describeErr).Err()
	}

	return &workflowservice.DescribeNamespaceResponse{
		NamespaceInfo: &namespace.NamespaceInfo{Name: r.GetNamespace(), State: s.state},
	}, nil
}

func (s *namespaceServer) RegisterNamespace(context.Context, *workflowservice.RegisterNamespaceRequest) (*workflowservice.RegisterNamespaceResponse, error) {
	s.calls = append(s.calls, "register")
	if s.registerErr != nil {
		return nil, serviceerror.ToStatus(s.registerErr).Err()
	}

	return &workflowservice.RegisterNamespaceResponse{}, nil
}

func (s *namespaceServer) UpdateNamespace(context.Context, *workflowservice.UpdateNamespaceRequest) (*workflowservice.UpdateNamespaceResponse, error) {
	s.calls = append(s.calls, "update")
	return &workflowservice.UpdateNamespaceResponse{}, nil
}

// TestNewClient_registerNamespace asserts a missing namespace is registered and an
// existing one is updated.
func TestNewClient_registerNamespace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		server  *namespaceServer
		calls   []string
		wantErr string
	}{
		{
			name:   "missing",
			server: &namespaceServer{describeErr: serviceerror.NewNamespaceNotFound("demo")},
			calls:  []string{"describe", "register"},
		},
		{
			name: "registered by another client in the meantime",
			server: &namespaceServer{
				describeErr: serviceerror.NewNamespaceNotFound("demo"),
				registerErr: serviceerror.NewNamespaceAlreadyExists("exists"),
			},
			calls: []string{"describe", "register"},
		},
		{
			name: "registration denied",
			server: &namespaceServer{
				describeErr: serviceerror.NewNamespaceNotFound("demo"),
				registerErr: serviceerror.NewPermissionDenied("denied", ""),
			},
			calls:   []string{"describe", "register"},
			wantErr: "failed to register temporal namespace",
		},
		{
			name:   "existing",
			server: &namespaceServer{state: enums.NAMESPACE_STATE_REGISTERED}, //nolint:nosnakecase
			calls:  []string{"describe", "update"},
		},
		{
			name:    "deleted",
			server:  &namespaceServer{state: enums.NAMESPACE_STATE_DELETED}, //nolint:nosnakecase
			calls:   []string{"describe"},
			wantErr: "existing state",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var lc net.ListenConfig

			listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
			require.NoError(t, err)

			srv := grpc.NewServer()
			workflowservice.RegisterWorkflowServiceServer(srv, tt.server)

			go func() { _ = srv.Serve(listener) }()

			t.Cleanup(srv.Stop)

			c, err := keeltemporal.NewClient(t.Context(), listener.Addr().String(),
				keeltemporal.ClientWithOtelEnabled(false),
				keeltemporal.ClientWithRegisterNamespace(&workflowservice.RegisterNamespaceRequest{Namespace: "demo"}),
			)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
				c.Close()
			}

			assert.Equal(t, tt.calls, tt.server.calls)
		})
	}
}
