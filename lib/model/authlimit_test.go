// SPDX-License-Identifier: Apache-2.0

package model_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestAuthTypeLimit_Given_the_kind_of_request_Then_only_connection_requests_are_limited(t *testing.T) {
	// Before: a GraphQL subscription offered every scheme and used none of them.
	plain := model.RequestVersion{}
	query := model.RequestVersion{Body: model.Body{GraphQL: &model.GraphQL{Query: "{ me }"}}}
	subscription := model.RequestVersion{Body: model.Body{GraphQL: &model.GraphQL{Query: "subscription { tick }"}}}
	socket := model.RequestVersion{Async: &model.Async{Protocol: model.ProtocolWS}}
	queue := model.RequestVersion{Async: &model.Async{Protocol: model.ProtocolMQTT}}

	_, plainLimited := model.AuthTypeLimit(plain)
	_, queryLimited := model.AuthTypeLimit(query)
	subAllowed, subLimited := model.AuthTypeLimit(subscription)
	socketAllowed, socketLimited := model.AuthTypeLimit(socket)
	queueAllowed, queueLimited := model.AuthTypeLimit(queue)

	if plainLimited || queryLimited {
		t.Errorf("an HTTP request or a query takes any scheme: %v %v", plainLimited, queryLimited)
	}
	if !subLimited || !slices.Equal(subAllowed, socketAllowed) || !socketLimited || !slices.Contains(subAllowed, model.AuthAPIKey) {
		t.Errorf("a subscription is a WebSocket: %v %v / %v %v", subAllowed, subLimited, socketAllowed, socketLimited)
	}
	if !queueLimited || len(queueAllowed) != 0 {
		t.Errorf("a queue takes none: %v %v", queueAllowed, queueLimited)
	}
}

func TestAuthTypeLimit_Given_a_grpc_call_Then_only_the_client_certificate_is_an_auth_block(t *testing.T) {
	// Before: the Auth tab of a gRPC call listed every scheme though only mtls does anything.
	call := model.RequestVersion{GRPC: &model.GRPC{}}

	allowed, limited := model.AuthTypeLimit(call)

	if !limited || !slices.Equal(allowed, []string{model.AuthMutualTLS}) {
		t.Fatalf("allowed %v limited %v", allowed, limited)
	}
}
