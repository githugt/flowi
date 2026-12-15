// SPDX-License-Identifier: AGPL-3.0-or-later

package preflight

import (
	"fmt"
	"net"
	"strings"
)

// ServerHostEnv is the variable the Wails server build reads for the address it listens on.
const ServerHostEnv = "WAILS_SERVER_HOST"

// CheckServerHost refuses a listen address that is not on this machine. The server build (`-tags server`) serves every
// bridge service over HTTP with no sign-in, among them the calls that read a secret and open a path, so it is for looking
// at the front end from a browser on the same machine and for nothing else. host is the value of WAILS_SERVER_HOST; ""
// is the default, localhost.
//
// Before: the Dockerfile for the server build set WAILS_SERVER_HOST=0.0.0.0, which published all of it to the network.
func CheckServerHost(host string) error {
	h := strings.TrimSpace(host)
	if h == "" || strings.EqualFold(h, "localhost") {
		return nil
	}
	h = strings.Trim(h, "[]") // an IPv6 address may come in brackets
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("%s=%q is not a loopback address: the server build has no sign-in and exposes every bridge call "+
		"(secrets, files), so it only listens on localhost, 127.0.0.1 or ::1; unset %s", ServerHostEnv, host, ServerHostEnv)
}
