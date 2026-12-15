// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/graphqlx"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/model"
)

// ProtocolsBackend is the protocol-specific calls: gRPC, GraphQL and message connections. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type ProtocolsBackend interface {
	// GenerateGRPCRequests makes a gRPC request per method of base's schema.
	GenerateGRPCRequests(collection model.ID, base model.GRPC, methods []grpcx.Method) (flowi.GeneratedGRPC, error)
	// GRPCMethods lists the methods of the schema the gRPC version v would use.
	GRPCMethods(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) ([]grpcx.Method, error)
	// GraphQLSchema asks the server of the GraphQL version v for its schema (introspection).
	GraphQLSchema(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (graphqlx.Schema, error)
	// OpenConnection connects the message version v and keeps the connection open for the caller to drive and close.
	OpenConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (*engine.Kept, error)
	// TestConnection connects and signs in as the message or database version v would, sending and reading nothing.
	TestConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (engine.Probe, error)
}
