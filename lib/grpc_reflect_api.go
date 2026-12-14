// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"strings"

	"github.com/githugt/flowi/lib/grpcx"
)

// ReflectGRPC asks the gRPC server at server (grpc://host:port, grpcs://host:port or host:port) what it offers by its
// reflection service and lists the methods of every service it names, each with an example message. It sends no call
// and writes nothing. A server without reflection is an error that says so; GenerateGRPCRequests turns the methods
// into requests. The server is taken as written: a template is not rendered, so use an address.
func (w *Workspace) ReflectGRPC(ctx context.Context, server string) ([]grpcx.Method, error) {
	server = strings.TrimSpace(server)
	if server == "" || strings.Contains(server, "{{") {
		return nil, errors.New("name the server as an address, such as grpc://localhost:50051 or api.example.com:443")
	}
	return grpcx.Methods(ctx, grpcx.Call{Server: server})
}
