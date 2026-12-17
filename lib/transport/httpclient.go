// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"net"
	"net/http"
	"time"
)

// HTTPTransport is the transport of the HTTP-based protocols (WebSocket, SSE, GraphQL over WebSocket): the default one,
// with the run's TLS settings and, when the run is watched, a dialer that notes the connection it makes.
func HTTPTransport(op Operation) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = op.TLS
	if op.Watch != nil {
		t.DialContext = op.Watch.DialContext(&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second})
	}
	return t
}
