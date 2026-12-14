// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"strconv"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/graphqlx"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.ProtocolsBackend, over the state in Backend.

// GenerateGRPCRequests records the call and returns GeneratedGRPC.
func (f *Backend) GenerateGRPCRequests(_ model.ID, base model.GRPC, methods []grpcx.Method) (flowi.GeneratedGRPC, error) {
	f.record("GenerateGRPCRequests " + base.Server + " " + strconv.Itoa(len(methods)))
	return f.GeneratedGRPC, f.NewErr
}

// GRPCMethods returns GRPCMethods, or GRPCMethodsErr when it is set.
func (f *Backend) GRPCMethods(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) ([]grpcx.Method, error) {
	f.record("GRPCMethods")
	if f.GRPCMethodsErr != nil {
		return nil, f.GRPCMethodsErr
	}
	return f.GRPCMethodList, nil
}

// OpenConnection returns KeptConn, or KeptErr when it is set.
func (f *Backend) OpenConnection(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) (*engine.Kept, error) {
	f.record("OpenConnection")
	return f.KeptConn, f.KeptErr
}

// GraphQLSchema returns SchemaOf, or SchemaErr when it is set.
func (f *Backend) GraphQLSchema(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) (graphqlx.Schema, error) {
	f.record("GraphQLSchema")
	return f.SchemaOf, f.SchemaErr
}

// TestConnection records the call and returns ConnectionProbe, or ConnectionErr when it is set.
func (f *Backend) TestConnection(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) (engine.Probe, error) {
	f.record("TestConnection")
	return f.ConnectionProbe, f.ConnectionErr
}
