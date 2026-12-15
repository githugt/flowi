// SPDX-License-Identifier: Apache-2.0

package dataset_test

import (
	"net"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/internal/netwatch"
)

// hangUp is a server that takes a connection and drops it: the query fails, but it did connect.
func hangUp(t *testing.T) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return ln.Addr().String()
}

func TestDefault_Given_a_watched_query_Then_the_watch_has_the_address_the_driver_connected_to(t *testing.T) {
	addr := hangUp(t)
	for _, tc := range []struct{ name, driver, server string }{
		{"postgres", "postgres", "postgres://u:p@" + addr + "/db?sslmode=disable"},
		{"mysql", "mysql", "mysql://u:p@" + addr + "/db"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := netwatch.New()

			_, err := dataset.Default().Run(t.Context(), dataset.Query{Driver: tc.driver, Server: tc.server, Statement: "SELECT 1", Timeout: 2 * time.Second, Watch: w})

			c := w.Conn()
			if err == nil || c == nil || c.Remote != addr || c.Local == "" {
				t.Fatalf("err %v conn %+v, want a connection to %s that the server then dropped", err, c, addr)
			}
		})
	}
}
