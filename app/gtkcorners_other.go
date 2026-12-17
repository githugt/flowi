// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !(linux && cgo && !gtk3 && !android && !server && !purego)

package main

// canRoundFrameless is false where the window's corners cannot be made clear by us: the window keeps what the system gives it
// (square on Linux builds without GTK 4 cgo, rounded by the system on Windows 11).
const canRoundFrameless = false

func clearFramelessBackground() {}
