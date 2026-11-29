// SPDX-License-Identifier: Apache-2.0

// Package nethost says whether an address stays on this machine or a private network, where plain http, ws, amqp
// and the like are the usual choice. The request checks (a credential sent in clear text) and the API description
// checks (a server that is not encrypted) ask it, so one rule serves both and a host is not "local" in one and
// "remote" in the other.
//
// Before: the description check knew only localhost and loopback addresses and did not read user:password@ in front of
// the host, so amqp://flowi:flowi@localhost was reported as leaving the machine; the request check read a host with
// no dot as private, which an IPv6 address such as 2001:db8::1 does not deserve.
package nethost

import (
	"net"
	"strings"
)

// Authority is the host of an address written with or without a scheme, a path, a user:password@ and a port: the
// part a person would call the host name. "flowi:pw@localhost:5673/x" is "localhost"; "[::1]:9" is "::1".
func Authority(address string) string {
	if _, rest, ok := strings.Cut(address, "://"); ok {
		address = rest
	}
	if i := strings.IndexAny(address, "/?#"); i >= 0 {
		address = address[:i]
	}
	if i := strings.LastIndex(address, "@"); i >= 0 {
		address = address[i+1:]
	}
	if strings.HasPrefix(address, "[") {
		if end := strings.Index(address, "]"); end > 0 {
			return address[1:end]
		}
	}
	if strings.Count(address, ":") == 1 { // host:port; a bare IPv6 address has several colons and no port
		address, _, _ = strings.Cut(address, ":")
	}
	return address
}

// Private says whether host (as Authority returns it) is this machine, a name on a local network, or an address of a
// private range: a name with no dot ("rabbitmq" in a compose file), .local and .localhost names, and loopback,
// private, link-local and unspecified addresses.
func Private(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
	}
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || !strings.Contains(host, ".")
}

// Redacted is address with the user:password@ in front of its host taken out, for a message that names the address:
// a password does not belong in the Problems list.
func Redacted(address string) string {
	scheme := ""
	rest := address
	if before, after, ok := strings.Cut(address, "://"); ok {
		scheme, rest = before+"://", after
	}
	end := len(rest)
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		end = i
	}
	if at := strings.LastIndex(rest[:end], "@"); at >= 0 {
		rest = rest[at+1:]
	}
	return scheme + rest
}
