// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/graphqlx"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.ProtocolsBackend = (*Workspace)(nil)

// GenerateGRPCRequests creates a gRPC request for each method.
func (b *Workspace) GenerateGRPCRequests(collection model.ID, base model.GRPC, methods []grpcx.Method) (flowi.GeneratedGRPC, error) {
	b.guard.Check("GenerateGRPCRequests")
	return b.w().Requests().GenerateGRPC(collection, base, methods)
}

// GRPCMethods lists the methods of the schema a gRPC version would use.
func (b *Workspace) GRPCMethods(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) ([]grpcx.Method, error) {
	b.guard.Check("GRPCMethods")
	return b.w().Sending().GRPCMethods(ctx, t, v, o)
}

// GraphQLSchema asks the server of a GraphQL version for its schema.
func (b *Workspace) GraphQLSchema(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (graphqlx.Schema, error) {
	b.guard.Check("GraphQLSchema")
	return b.w().Sending().GraphQLSchema(ctx, t, v, o)
}

// OpenConnection connects a message version and keeps it open.
func (b *Workspace) OpenConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (*engine.Kept, error) {
	b.guard.Check("OpenConnection")
	return b.w().Sending().OpenConnection(ctx, t, v, o)
}

// TestConnection tests the connection of a version of any kind of request.
func (b *Workspace) TestConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (engine.Probe, error) {
	b.guard.Check("TestConnection")
	return b.w().Sending().TestConnection(ctx, t, v, o)
}
