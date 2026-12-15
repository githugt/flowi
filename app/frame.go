// SPDX-License-Identifier: AGPL-3.0-or-later

package main

// ownFrameEnv, when set to anything, keeps the system's own title bar and window buttons on Linux and Windows.
const ownFrameEnv = "FLOWI_NATIVE_FRAME"

// ownFrameQuery is how the page learns that the window has no frame of its own to lean on, so that it draws the
// window's buttons itself (the tab strip is then also what the window is dragged by).
const ownFrameQuery = "frame=own"

// drawsOwnFrame reports whether the window is made without the system's frame: on Linux and Windows, unless the
// person asked for the system's (ownFrameEnv). macOS keeps its hidden inset title bar, whose buttons the system draws.
func drawsOwnFrame(goos string, getenv func(string) string) bool {
	if goos == "darwin" {
		return false
	}
	return getenv(ownFrameEnv) == ""
}

// roundQuery tells the page that the window behind it is clear, so the page draws the window's rounded corners itself.
const roundQuery = "round=1"

// startURL is the page the window opens, told whether it has to draw the window's buttons and its corners.
func startURL(ownFrame, round bool) string {
	switch {
	case ownFrame && round:
		return "/?" + ownFrameQuery + "&" + roundQuery
	case ownFrame:
		return "/?" + ownFrameQuery
	}
	return "/"
}
