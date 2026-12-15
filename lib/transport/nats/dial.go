// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"context"
	"net"
)

// watchedDialer makes the connection through a watched dial function; it is the CustomDialer the client library takes.
type watchedDialer struct {
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

func (d watchedDialer) Dial(network, address string) (net.Conn, error) {
	return d.dial(context.Background(), network, address)
}
