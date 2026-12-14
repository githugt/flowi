// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build server

package main

import (
	"fmt"
	"os"

	"github.com/githugt/flowi/app/internal/preflight"
)

// systemReady has no web view to check in the server build, but it refuses to start when WAILS_SERVER_HOST names an
// address that is not on this machine: the server has no sign-in and serves every bridge call (secrets, files).
// main calls it first, so the refusal comes before anything is opened.
func systemReady() bool {
	if err := preflight.CheckServerHost(os.Getenv(preflight.ServerHostEnv)); err != nil {
		fmt.Fprintln(os.Stderr, "flowi:", err)
		return false
	}
	return true
}
