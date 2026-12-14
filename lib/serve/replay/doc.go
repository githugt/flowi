// SPDX-License-Identifier: Apache-2.0

// Package replay is the replayer: an http.Handler that answers requests
// with responses the user already has, the pinned examples next to a
// request file and the saved responses in the workspace data dir, instead
// of calling the real API.
//
// A request matches a saved request by method and URL path (see route.go);
// the response is the request's default one unless X-Flowi-Status or
// X-Flowi-Example pick another (see picks.go). The handler reads files on
// each call, so a pinned example shows up at once; Refresh rebuilds the
// route table after requests are added or changed.
//
// Which response answers is decided by the call's steering headers, then by the "when" conditions of the examples
// (equals, contains, regex, JSONPath; the most specific match wins), then by sequence and default rules. Bodies and
// header values are templates read in a sandbox (fill.go); an operation with a response schema and no example gets a
// synthesized body (synth.go); strict mode answers calls that break the API description with a problem document
// (strict.go). docs/replayer.md describes all of it.
//
// The package keeps no global state. The time source for simulated latency
// is injected (Options.Sleep) so tests do not wait.
package replay
