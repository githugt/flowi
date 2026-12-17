// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux && cgo && !gtk3 && !android && !server && !purego

package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

// A window with no title bar still has the theme's square, opaque background behind the page, so the page's rounded corners
// would show a square of that colour at each corner. Make it clear for the windows made without a frame (Wails gives them
// the class "wails-frameless"), and let the page draw the corners.
static void flowiClearFramelessBackground(void) {
	GdkDisplay *display = gdk_display_get_default();
	if (display == NULL) return;
	GtkCssProvider *provider = gtk_css_provider_new();
	gtk_css_provider_load_from_string(provider,
		"window.wails-frameless, window.wails-frameless.background { background: transparent; box-shadow: none; border: 0; }");
	gtk_style_context_add_provider_for_display(display, GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION + 1);
	g_object_unref(provider);
}
*/
import "C"

// canRoundFrameless is true where the window's corners can be made clear, so that the page draws them rounded.
const canRoundFrameless = true

// clearFramelessBackground makes the frameless window's own background clear. Call it on the main thread.
func clearFramelessBackground() { C.flowiClearFramelessBackground() }
